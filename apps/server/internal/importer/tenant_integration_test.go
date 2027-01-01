//go:build integration

package importer_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/importer"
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

// 두 번을 함께 시작해도 블로그는 하나고 버전은 한 번만 오른다.
func TestRunTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := f.importer.Run(t.Context(), "sample"); err != nil {
				t.Errorf("Run() error = %v", err)
			}
		})
	}
	wg.Wait()
	f.expect(t, `SELECT concat_ws('|', slug, content_version) FROM blogs`, "sample|1")
	fresh := setup(t)
	fresh.run(t)
	sameRows(t, "together vs alone", f.published(t), fresh.published(t))
}

// 빈 DB에서 두 블로그를 함께 가져오면 하나는 다시 하라고 할 수 있다. 그래도 이미지 키는 자기 블로그의 것이어야 한다.
func TestRunTogetherForTwoBlogs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	other := f.twin(t)
	run := func(f *fixture, slug string) {
		for range 2 {
			_, err := f.importer.Run(t.Context(), slug)
			if err == nil {
				return
			}
			if !strings.Contains(err.Error(), "run the import again") {
				t.Errorf("Run(%s) error = %v", slug, err)
			}
		}
		t.Errorf("Run(%s) did not succeed in two tries", slug)
	}
	var wg sync.WaitGroup
	wg.Go(func() { run(f, "sample") })
	wg.Go(func() { run(other, "twin") })
	wg.Wait()
	f.expect(t, `SELECT slug FROM blogs ORDER BY slug`, "sample", "twin")
	f.expect(t, `SELECT key FROM media WHERE key NOT LIKE 'blogs/' || blog_id || '/%'`)
}
