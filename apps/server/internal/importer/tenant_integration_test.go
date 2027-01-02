//go:build integration

package importer_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/importer"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
)

// twin은 같은 DB에 slug만 다르고 나머지(Directus의 식별자, 번호, 이름, 이미지)가 모두 같은 블로그를 가져오는 것이다.
func (f *fixture) twin(t *testing.T) *fixture {
	t.Helper()
	source := directustest.New(t)
	source.Set("blogs", "blog-2", "slug", "unused")
	source.Set("blogs", "blog-1", "slug", "twin")
	client := directus.New(source.URL, "")
	client.RetryDelay = time.Millisecond
	return &fixture{source: source, bucket: f.bucket, conn: f.conn, importer: &importer.Importer{
		Source: client, Bucket: f.bucket, Store: f.importer.Store, MediaURL: f.importer.MediaURL,
	}}
}

// 이름과 식별자가 모두 겹치는 블로그가 있어도 한쪽에서 한 일이 다른 쪽을 건드리지 않는다.
func TestOtherBlogIsUntouched(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	sample := f.snapshot(t, "sample")
	other := f.twin(t)
	if report, err := other.importer.Run(t.Context(), "twin"); err != nil || report.Posts.Created != 2 || report.Media.Created != 4 {
		t.Fatalf("Run() = %+v, %v", report, err)
	}
	sameRows(t, "sample after importing twin", f.snapshot(t, "sample"), sample)
	// 이미지는 내용이 같아도 블로그마다 따로 둔다
	f.expect(t, `SELECT m.key FROM media m WHERE m.key NOT LIKE 'blogs/' || m.blog_id || '/%'`)
	f.expect(t, `SELECT p.number::text FROM posts p WHERE p.content_html NOT LIKE '%/blogs/' || p.blog_id || '/%'`)

	// 지울 수 있는 것은 모두 지우고 나머지는 이름을 바꾼다
	f.exec(t, `INSERT INTO post_tombstones SELECT id, 2, now() FROM blogs WHERE slug = 'twin'`)
	twin := f.snapshot(t, "twin")
	f.source.Set("users", "user-1", "nickname", "다른 이름")
	f.source.Set("posts", "post-1", "post_idx", 2)
	f.source.Set("posts", "post-2", "post_idx", 1)
	f.source.Set("tags", "tag-1", "slug", "image")
	f.source.Set("tags", "tag-2", "slug", "intro")
	f.source.Set("posts", "post-1", "tags", []any{})
	f.source.Set("posts", "post-1", "series", []any{})
	f.source.Set("posts", "post-2", "series", []any{})
	f.remove("series", "series-1")
	f.remove("navigations", "nav-child", "nav-root")
	f.source.Set("categories", "category-child", "parent_id", nil)
	f.remove("categories", "category-root")
	f.source.SetAsset("asset-wide", directustest.PNG(t, 800, 600))
	f.run(t)
	sameRows(t, "twin after changing sample", f.snapshot(t, "twin"), twin)
	f.source.Set("posts", "post-1", "visibility", "protected")
	f.remove("posts", "post-2")
	f.run(t)
	sameRows(t, "twin after hiding posts of sample", f.snapshot(t, "twin"), twin)
}

// 사용자는 블로그에 속하지 않는다. 다른 블로그도 쓰는 사용자를 고치면 그 블로그의 글쓴이까지 바뀐다.
func TestSharedUserIsUntouched(t *testing.T) {
	t.Parallel()
	for name, share := range map[string]string{
		"다른 블로그도 가져온 사용자": `UPDATE legacy_ids SET user_id = 1 WHERE blog_id = 2 AND entity = 'user'`,
		"다른 블로그의 글쓴이":     `UPDATE posts SET author_id = 1 WHERE blog_id = 2`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.run(t)
			if _, err := f.twin(t).importer.Run(t.Context(), "twin"); err != nil {
				t.Fatal(err)
			}
			f.exec(t, share)
			users := `SELECT to_jsonb(u)::text FROM users u ORDER BY id`
			before := f.query(t, users)
			if report := f.run(t); report.Changed || len(report.SharedUsers) != 0 {
				t.Errorf("report without a change = %+v", report)
			}
			f.source.Set("users", "user-1", "nickname", "다른 이름")
			report := f.run(t)
			if report.Changed || !slices.Equal(report.SharedUsers, []string{"달토끼"}) {
				t.Errorf("report = %+v", report)
			}
			f.expect(t, users, before...)
		})
	}
}

// 함께 시작하면 하나만 돌고 나머지는 이유를 알리며 끝난다. 블로그는 하나고 버전은 한 번만 오른다.
func TestRunTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var (
		wg   sync.WaitGroup
		done atomic.Int32
	)
	for range 3 {
		wg.Go(func() {
			_, err := f.importer.Run(t.Context(), "sample")
			if err == nil {
				done.Add(1)
			} else if !errors.Is(err, store.ErrImportRunning) {
				t.Errorf("Run() error = %v", err)
			}
		})
	}
	wg.Wait()
	if done.Load() == 0 {
		t.Error("no run succeeded")
	}
	f.expect(t, `SELECT concat_ws('|', slug, content_version) FROM blogs`, "sample|1")
	fresh := setup(t)
	fresh.run(t)
	sameRows(t, "together vs alone", f.published(t), fresh.published(t))
}

// 다른 블로그끼리도 함께 돌지 않는다. 새 블로그의 id를 미리 보고 이미지 키에 쓰기 때문이다.
func TestRunTogetherForTwoBlogs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	other := f.twin(t)
	run := func(f *fixture, slug string) {
		waitFor(t, func() bool {
			_, err := f.importer.Run(t.Context(), slug)
			if err != nil && !errors.Is(err, store.ErrImportRunning) {
				t.Errorf("Run(%s) error = %v", slug, err)
			}
			return err == nil
		})
	}
	var wg sync.WaitGroup
	wg.Go(func() { run(f, "sample") })
	wg.Go(func() { run(other, "twin") })
	wg.Wait()
	f.expect(t, `SELECT slug FROM blogs ORDER BY slug`, "sample", "twin")
	f.expect(t, `SELECT key FROM media WHERE key NOT LIKE 'blogs/' || blog_id || '/%'`)
}

// 오래된 원본을 든 가져오기가 나중에 끝나며 그 사이에 숨긴 글을 다시 공개하면 안 된다.
// 먼저 시작한 것이 끝날 때까지 다음 것은 원본도 읽지 않고 거절된다.
func TestStaleRunDoesNotPublishAgain(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)

	reached, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	slow := *f.importer
	slow.Bucket = hookBucket{f.bucket, func(context.Context) error {
		once.Do(func() { close(reached) })
		<-release
		return nil
	}}
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := slow.Run(t.Context(), "sample"); err != nil {
			t.Errorf("slow run: %v", err)
		}
	})
	// 느린 쪽은 원본을 다 읽고 이미지를 옮기는 중이다
	<-reached
	f.source.Set("posts", "post-1", "visibility", "protected")
	f.source.Requests()
	_, err := f.importer.Run(t.Context(), "sample")
	// 느린 쪽이 아직 이미지를 받고 있을 수 있어 목록을 읽었는지만 본다
	requests := strings.Join(f.source.Requests(), "\n")
	close(release)
	wg.Wait()
	if !errors.Is(err, store.ErrImportRunning) || strings.Contains(requests, "/items/") {
		t.Errorf("Run() error = %v after requests %q", err, requests)
	}
	f.run(t)
	f.expect(t, `SELECT status FROM posts WHERE number = 1`, "draft")
}

// 실패하거나 취소돼도 잠금이 남아 다음 가져오기를 막지 않는다.
func TestLockIsReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.source.Break("/items/posts", status(http.StatusForbidden))
	if _, err := f.importer.Run(t.Context(), "sample"); err == nil {
		t.Error("Run() succeeded")
	}
	f.source.Break("/items/posts", nil)

	ctx, cancel := context.WithCancel(t.Context())
	canceled := *f.importer
	canceled.Bucket = hookBucket{f.bucket, func(ctx context.Context) error { cancel(); return ctx.Err() }}
	if _, err := canceled.Run(ctx, "sample"); !errors.Is(err, context.Canceled) {
		t.Errorf("Run() error = %v", err)
	}
	f.run(t)
}
