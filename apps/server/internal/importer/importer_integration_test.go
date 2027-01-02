//go:build integration

package importer_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bluenyang/my-blog/apps/server/internal/dbtest"
	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/importer"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
)

// memory는 메모리에 두는 저장소다.
type memory struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (m *memory) Has(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files[key] != nil, nil
}

func (m *memory) Put(_ context.Context, key, _ string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[key] = data
	return nil
}

type fixture struct {
	source   *directustest.Server
	bucket   *memory
	conn     *pgx.Conn
	importer *importer.Importer
}

// setup은 마이그레이션까지 마친 빈 DB와 가짜 Directus, 저장소를 준비한다.
func setup(t *testing.T) *fixture {
	t.Helper()
	url := dbtest.New(t)
	migrator, err := store.NewMigrator(url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := migrator.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	source := directustest.New(t)
	client := directus.New(source.URL, "")
	client.RetryDelay = time.Millisecond
	bucket := &memory{files: map[string][]byte{}}
	return &fixture{source: source, bucket: bucket, conn: conn, importer: &importer.Importer{
		Source: client, Bucket: bucket, Store: st, MediaURL: "https://media.example.com",
	}}
}

func (f *fixture) run(t *testing.T) importer.Report {
	t.Helper()
	report, err := f.importer.Run(t.Context(), "sample")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return report
}

// query는 첫 열의 글자들을 읽는다.
func (f *fixture) query(t *testing.T, sql string) []string {
	t.Helper()
	rows, err := f.conn.Query(t.Context(), sql)
	if err != nil {
		t.Fatal(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (f *fixture) expect(t *testing.T, sql string, want ...string) {
	t.Helper()
	if got := f.query(t, sql); !slices.Equal(got, want) {
		t.Errorf("%s\n got %q\nwant %q", sql, got, want)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	f := setup(t)
	report := f.run(t)
	if !report.Changed || report.ContentVersion != 1 || report.Posts.Created != 2 || report.Media.Created != 4 {
		t.Errorf("report = %+v", report)
	}
	if got := len(report.SkippedPosts); got != 3 || report.UnusedTags != 1 {
		t.Errorf("skipped %d posts, %d tags", got, report.UnusedTags)
	}

	f.expect(t, `SELECT concat_ws('|', slug, title, public_url, ccl_enabled, commercial_use, change_policy, content_version, next_post_number) FROM blogs`,
		"sample|예시 블로그|https://blog.example.com|t|f|shareAlike|1|6")
	// 순번은 번호가 아니라 발행한 순서다. 한국 시간 3월 2일 01:30은 UTC로 3월 1일이다
	f.expect(t, `SELECT concat_ws('|', number, series_position, published_at AT TIME ZONE 'UTC') FROM posts ORDER BY number`,
		"1|2|2025-03-01 16:30:00", "2|1|2025-03-01 03:00:00")
	f.expect(t, `SELECT concat_ws('|', c.slug, p.slug, c.icon, c.sort) FROM categories c LEFT JOIN categories p ON p.id = c.parent_id ORDER BY c.slug`,
		"go|language|mdi:go|1", "language|10")
	f.expect(t, `SELECT concat_ws('|', n.label, p.label, n.url) FROM navigations n LEFT JOIN navigations p ON p.id = n.parent_id ORDER BY n.label`,
		"링크", "저장소|링크|https://git.example.com")
	f.expect(t, `SELECT concat_ws('|', p.number, t.slug) FROM post_tags pt JOIN posts p ON p.id = pt.post_id JOIN tags t ON t.id = pt.tag_id ORDER BY 1`,
		"1|image", "1|intro", "2|image")
	f.expect(t, `SELECT nickname FROM users WHERE avatar_key LIKE 'blogs/1/%.webp'`, "달토끼")

	html := f.query(t, `SELECT content_html FROM posts ORDER BY number`)[0]
	for _, want := range []string{
		`src="https://media.example.com/blogs/1/`, ` 1000w"`, `width="1000" height="500"`,
		`width="640" height="360"`, `width="120" height="80"`, `<h2 id="그림">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html does not contain %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, f.source.URL) {
		t.Errorf("html has a directus url:\n%s", html)
	}
	for _, key := range f.query(t, `SELECT key FROM media UNION ALL SELECT v->>'key' FROM media, jsonb_array_elements(variants) v`) {
		if f.bucket.files[key] == nil {
			t.Errorf("%s is not uploaded", key)
		}
	}
}

func TestRunTwice(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	rows := `SELECT to_jsonb(p)::text FROM posts p ORDER BY id`
	before := f.query(t, rows)
	report := f.run(t)
	if report.Changed || report.ContentVersion != 1 || report.Uploaded != 0 || report.Posts.Unchanged != 2 {
		t.Errorf("report = %+v", report)
	}
	f.expect(t, rows, before...)
}

// 이름과 순서가 서로 바뀌어도 고유 제약에 걸리지 않고, 공개를 그만둔 글은 내린다.
func TestRunMovesNames(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.source.Set("tags", "tag-1", "slug", "image")
	f.source.Set("tags", "tag-2", "slug", "intro")
	f.source.Set("categories", "category-child", "slug", "language")
	f.source.Set("categories", "category-root", "slug", "go")
	f.source.Set("posts", "post-1", "post_idx", 2)
	f.source.Set("posts", "post-2", "post_idx", 1)
	f.source.Set("posts", "post-2", "published_at", "2025-04-01T00:00:00")
	if report := f.run(t); report.ContentVersion != 2 || report.Posts.Updated != 2 || report.Tags.Updated != 2 {
		t.Errorf("report = %+v", report)
	}
	f.expect(t, `SELECT concat_ws('|', number, slug, series_position) FROM posts ORDER BY number`,
		"1|먼저-발행한-글|2", "2|두-번째로-발행한-글|1")

	f.source.Set("posts", "post-1", "visibility", "protected")
	f.source.Edit("posts", func(items []directustest.Item) []directustest.Item {
		return slices.DeleteFunc(items, func(item directustest.Item) bool { return item["id"] == "post-2" })
	})
	report := f.run(t)
	if !slices.Equal(report.HiddenPosts, []int64{2}) || !slices.Equal(report.MissingPosts, []int64{1}) {
		t.Errorf("report = %+v", report)
	}
	f.expect(t, `SELECT concat_ws('|', number, status, series_position) FROM posts ORDER BY number`, "1|published|1", "2|draft")
}

func (f *fixture) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := f.conn.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

// 이미지 하나라도 받지 못하면 어느 글의 무엇인지 알리고 아무것도 쓰지 않는다.
func TestRunWithoutImage(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.source.SetAsset("asset-moving", nil)
	_, err := f.importer.Run(t.Context(), "sample")
	problems, ok := errors.AsType[*importer.ProblemsError](err)
	if !ok || len(problems.Problems) != 1 || !strings.Contains(problems.Problems[0], "asset-moving (post 2)") {
		t.Errorf("Run() error = %v", err)
	}
	f.expect(t, `SELECT slug FROM blogs`)
}

// DB에 쓰다 실패하면 모두 되돌리고, 다시 돌리면 올려 둔 이미지를 그대로 쓴다.
func TestRunAfterFailedWrite(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.exec(t, `CREATE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'disk full'; END $$`)
	f.exec(t, `CREATE TRIGGER fail BEFORE INSERT ON post_tags FOR EACH ROW EXECUTE FUNCTION fail()`)
	if _, err := f.importer.Run(t.Context(), "sample"); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Run() error = %v", err)
	}
	f.expect(t, `SELECT slug FROM blogs UNION ALL SELECT slug FROM posts UNION ALL SELECT nickname FROM users`)

	f.exec(t, `DROP TRIGGER fail ON post_tags`)
	if report := f.run(t); report.Uploaded != 0 || report.ContentVersion != 1 {
		t.Errorf("report = %+v", report)
	}
	// 앞에서 본 id를 그대로 썼고, 다음 블로그는 다른 id를 받는다
	f.exec(t, `INSERT INTO blogs (slug, title, description, public_url, ccl_enabled, commercial_use, change_policy)
		VALUES ('next', 'n', '', 'https://next.example.com', false, false, 'allow')`)
	f.expect(t, `SELECT id::text FROM blogs ORDER BY id`, "1", "2")
}

// Directus에서 사라진 분류는 지우되, 남겨 둔 글이 쓰는 것은 상위까지 남긴다.
func TestRunRemovesUnused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	remove := func(collection string, ids ...string) {
		f.source.Edit(collection, func(items []directustest.Item) []directustest.Item {
			return slices.DeleteFunc(items, func(item directustest.Item) bool { return slices.Contains(ids, item["id"].(string)) })
		})
	}
	// 글을 다른 카테고리로 옮기고 원래 것은 상위와 함께 지운다. 새 카테고리가 지운 것의 slug를 쓴다
	f.source.Edit("categories", func(items []directustest.Item) []directustest.Item {
		return append(items, directustest.Item{"id": "category-new", "blog_id": "blog-1", "slug": "new", "name": "새 분류"})
	})
	moved := []any{map[string]any{"categories_id": "category-new"}}
	f.source.Set("posts", "post-1", "categories", moved)
	f.source.Set("posts", "post-3", "categories", moved)
	remove("posts", "post-2")
	remove("categories", "category-child", "category-root")
	remove("navigations", "nav-child", "nav-root")
	if report := f.run(t); !slices.Equal(report.Kept, []string{"category language", "category go"}) || report.Navigations.Removed != 2 {
		t.Errorf("report = %+v", report)
	}

	f.exec(t, `DELETE FROM posts WHERE number = 2`)
	if report := f.run(t); report.Categories.Removed != 2 || report.ContentVersion != 3 {
		t.Errorf("report = %+v", report)
	}
	f.expect(t, `SELECT slug FROM categories`, "new")
}
