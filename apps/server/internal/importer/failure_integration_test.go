//go:build integration

package importer_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/importer"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
)

// hookBucket은 저장소를 쓰기 전에 before를 부른다. before가 실패하면 저장소도 실패한다.
type hookBucket struct {
	media.Bucket
	before func(ctx context.Context) error
}

func (b hookBucket) Has(ctx context.Context, key string) (bool, error) {
	if err := b.before(ctx); err != nil {
		return false, err
	}
	return b.Bucket.Has(ctx, key)
}

func status(code int) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.WriteHeader(code) }
}

func body(data []byte) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { _, _ = w.Write(data) }
}

// 무엇이 실패하든 이미 있던 내용은 그대로고, 고쳐지면 밀린 것까지 한 번에 들어온다.
func TestFailedRerunKeepsRows(t *testing.T) {
	t.Parallel()
	big := make([]byte, directus.MaxAsset+1)
	tests := []struct {
		name, path string
		answer     func(http.ResponseWriter)
		want       string
	}{
		{"이미지 404", "/assets/asset-new", status(http.StatusNotFound), "status 404"},
		{"이미지 403", "/assets/asset-new", status(http.StatusForbidden), "status 403"},
		{"이미지 500", "/assets/asset-new", status(http.StatusInternalServerError), "status 500"},
		{"이미지가 끊김", "/assets/asset-new", directustest.Truncate(directustest.PNG(t, 30, 30)), "unexpected EOF"},
		{"잘린 이미지", "/assets/asset-new", body(directustest.PNG(t, 30, 30)[:50]), "inspect image/png"},
		{"이미지 대신 HTML", "/assets/asset-new", body([]byte("<!doctype html><p>로그인</p>")), "unsupported file type"},
		{"이미지가 빔", "/assets/asset-new", body(nil), "unsupported file type"},
		{"이미지가 큼", "/assets/asset-new", body(big), "over"},
		{"목록이 끊김", "/items/posts", directustest.Truncate([]byte(`{"data":[`)), "unexpected EOF"},
		{"목록이 JSON이 아님", "/items/tags", body([]byte(`{"data":[`)), "decode"},
		{"목록 401", "/items/categories", status(http.StatusUnauthorized), "status 401"},
		{"글쓴이 403", "/users", status(http.StatusForbidden), "status 403"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.run(t)
			before := f.snapshot(t, "sample")
			f.source.SetAsset("asset-new", directustest.PNG(t, 30, 30))
			f.source.Set("posts", "post-1", "title", "고친 제목")
			f.source.Set("posts", "post-2", "content", "![]("+f.source.URL+"/assets/asset-new)")
			f.source.Break(tt.path, tt.answer)
			_, err := f.importer.Run(t.Context(), "sample")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Run() error = %v, want %q", err, tt.want)
			}
			if problems, ok := errors.AsType[*importer.ProblemsError](err); strings.HasPrefix(tt.path, "/assets/") &&
				(!ok || len(problems.Problems) != 1 || !strings.Contains(problems.Problems[0], "asset-new (post 2)")) {
				t.Errorf("Run() error does not tell which image failed: %v", err)
			}
			sameRows(t, "rows", f.snapshot(t, "sample"), before)

			f.source.Break(tt.path, nil)
			if report := f.run(t); report.ContentVersion != 2 || report.Posts.Updated != 2 {
				t.Errorf("report = %+v", report)
			}
		})
	}
}

// 쓰기의 어느 단계에서 실패해도 앞에서 쓴 것까지 되돌리고, 다시 돌리면 끝난다.
func TestFailedWriteRollsBack(t *testing.T) {
	t.Parallel()
	for _, step := range []string{
		"UPDATE ON users", "INSERT ON media", "INSERT ON legacy_ids", "UPDATE ON categories", "DELETE ON tags", "UPDATE ON series",
		"DELETE ON navigations", "UPDATE ON posts", "DELETE ON post_tags", "UPDATE ON blogs",
	} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.run(t)
			f.source.Set("users", "user-1", "nickname", "새 이름")
			f.source.SetAsset("asset-wide", directustest.PNG(t, 800, 600))
			f.source.Set("categories", "category-root", "name", "새 분류")
			f.source.Set("posts", "post-1", "tags", link("tags_id", "tag-2"))
			f.add("navigations", item{"id": "nav-new", "label": "새 링크"})
			f.source.Set("posts", "post-2", "published_at", "2025-04-01T00:00:00")
			f.source.Set("series", "series-1", "name", "새 시리즈")
			f.remove("navigations", "nav-child")
			f.exec(t, `CREATE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'disk full'; END $$;
				CREATE TRIGGER fail AFTER `+step+` FOR EACH ROW EXECUTE FUNCTION fail()`)
			before := f.snapshot(t, "sample")
			if _, err := f.importer.Run(t.Context(), "sample"); err == nil || !strings.Contains(err.Error(), "disk full") {
				t.Errorf("Run() error = %v", err)
			}
			sameRows(t, "rows", f.snapshot(t, "sample"), before)

			f.exec(t, `DROP FUNCTION fail() CASCADE`)
			if report := f.run(t); report.ContentVersion != 2 || report.Uploaded != 0 {
				t.Errorf("report = %+v", report)
			}
		})
	}
}

// 저장소가 멈추거나 사람이 멈추면 DB에는 아무것도 쓰지 않고 끝난다.
func TestBucketFailure(t *testing.T) {
	t.Parallel()
	t.Run("저장소 오류", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.importer.Bucket = hookBucket{f.bucket, func(context.Context) error { return errors.New("bucket is down") }}
		_, err := f.importer.Run(t.Context(), "sample")
		if _, ok := errors.AsType[*importer.ProblemsError](err); !ok || !strings.Contains(err.Error(), "bucket is down") {
			t.Errorf("Run() error = %v", err)
		}
		f.expect(t, `SELECT slug FROM blogs`)
	})
	t.Run("이미지를 옮기다 취소", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		ctx, cancel := context.WithCancel(t.Context())
		f.importer.Bucket = hookBucket{f.bucket, func(ctx context.Context) error { cancel(); return ctx.Err() }}
		if _, err := f.importer.Run(ctx, "sample"); !errors.Is(err, context.Canceled) {
			t.Errorf("Run() error = %v", err)
		}
		f.expect(t, `SELECT slug FROM blogs`)
	})
	t.Run("DB에 쓰다 취소", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		f.exec(t, `CREATE SEQUENCE reached;
			CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM nextval('reached'), pg_sleep(20); RETURN NEW; END $$;
			CREATE TRIGGER slow BEFORE INSERT ON posts FOR EACH ROW EXECUTE FUNCTION slow()`)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := f.importer.Run(ctx, "sample")
			done <- err
		}()
		// 시퀀스는 트랜잭션 밖에서도 보여 쓰기가 글까지 왔는지 알 수 있다
		waitFor(t, func() bool { return f.query(t, `SELECT is_called::text FROM reached`)[0] == "true" })
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Run() error = %v", err)
		}
		f.expect(t, `SELECT slug FROM blogs UNION ALL SELECT slug FROM tags`)
		// 쓰다 멈춘 연결이 쥐던 잠금도 풀린다
		f.exec(t, `DROP FUNCTION slow() CASCADE`)
		f.run(t)
	})
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ready(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

// Directus를 내리면 깨질 주소가 본문에 있으면 아무것도 쓰지 않고 어느 글인지 알린다.
func TestBodyProblems(t *testing.T) {
	t.Parallel()
	f := setup(t)
	tests := []struct{ name, content, want string }{
		{"다른 곳의 이미지", "![](https://images.example.com/a.png)", "image is not a directus file: https://images.example.com/a.png"},
		{"HTML로 쓴 이미지", `<img src="{directus}/assets/asset-small">`, "1 of 1 directus urls are not markdown images"},
		{"파일 링크", "![](<{directus}/assets/asset-small>) [내려받기]({directus}/assets/asset-small)", "1 of 2 directus urls"},
		// 마크다운에서 나눠 적어 원문에서는 못 찾아도 만든 HTML에서 찾는다
		{"엔티티로 적은 링크", "[내려받기](http:&#47;/" + strings.TrimPrefix(f.source.URL, "http://") + "/assets/asset-small)", "directus urls are left"},
	}
	for _, tt := range tests {
		f.source.Set("posts", "post-2", "content", strings.ReplaceAll(tt.content, "{directus}", f.source.URL))
		_, err := f.importer.Run(t.Context(), "sample")
		problems, ok := errors.AsType[*importer.ProblemsError](err)
		if !ok || len(problems.Problems) != 1 || !strings.HasPrefix(problems.Problems[0], "post 2: ") || !strings.Contains(problems.Problems[0], tt.want) {
			t.Errorf("%s: Run() error = %v, want %q", tt.name, err, tt.want)
		}
	}
	f.expect(t, `SELECT slug FROM blogs`)
}

// 내비게이션이 Directus를 가리키면 Directus를 내린 뒤 끊어진다.
func TestNavigationToDirectus(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.source.Set("navigations", "nav-child", "url", f.source.URL+"/assets/asset-small")
	_, err := f.importer.Run(t.Context(), "sample")
	problems, ok := errors.AsType[*importer.ProblemsError](err)
	if !ok || !slices.Equal(problems.Problems, []string{`navigation "저장소": url points to directus`}) {
		t.Errorf("Run() error = %v", err)
	}
	f.expect(t, `SELECT slug FROM blogs`)
}

// 저장소나 Directus가 멈췄을 때 수백 개를 하나씩 기다리지 않는다.
func TestTooManyFailures(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var content strings.Builder
	for i := range 60 {
		fmt.Fprintf(&content, "![](%s/assets/gone-%d)\n\n", f.source.URL, i)
	}
	f.source.Set("posts", "post-2", "content", content.String())
	_, err := f.importer.Run(t.Context(), "sample")
	if err == nil || !strings.Contains(err.Error(), "the rest were not tried") {
		t.Errorf("Run() error = %v", err)
	}
	if n := strings.Count(strings.Join(f.source.Requests(), "\n"), "/assets/gone-"); n > 20 {
		t.Errorf("%d missing images were requested", n)
	}
}
