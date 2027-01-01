//go:build integration

package importer_test

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/importer"
)

// blogTables는 blog_id가 있는 테이블이다.
var blogTables = []string{
	"media", "categories", "tags", "series", "posts", "post_tags", "navigations", "post_tombstones", "legacy_ids",
}

// snapshot은 블로그 하나의 모든 행을 그대로 담는다. 한 글자라도 달라지면 알 수 있다.
func (f *fixture) snapshot(t *testing.T, blog string) []string {
	t.Helper()
	parts := []string{
		// content_epoch는 DB마다 다른 무작위 값이다
		`SELECT 'blogs ' || (to_jsonb(x) - 'content_epoch')::text FROM blogs x WHERE slug = '%[1]s'`,
		`SELECT 'users ' || to_jsonb(x)::text FROM users x WHERE id IN (
			SELECT user_id FROM legacy_ids l JOIN blogs b ON b.id = l.blog_id WHERE b.slug = '%[1]s')`,
	}
	for _, table := range blogTables {
		parts = append(parts, `SELECT '`+table+` ' || to_jsonb(x)::text FROM `+table+` x JOIN blogs b ON b.id = x.blog_id WHERE b.slug = '%[1]s'`)
	}
	return f.query(t, fmt.Sprintf(strings.Join(parts, " UNION ALL ")+" ORDER BY 1", blog))
}

// published는 id와 가져온 차례에 매이지 않는 내용만 담는다. 처음부터 가져온 것과 비교하는 데 쓴다.
func (f *fixture) published(t *testing.T) []string {
	t.Helper()
	list := f.query(t, `
		SELECT concat_ws('|', 'blog', slug, title, description, public_url, ccl_enabled, commercial_use, change_policy, license_note, next_post_number) FROM blogs
		UNION ALL
		SELECT concat_ws('|', 'category', c.slug, c.name, c.icon, c.sort, '^' || p.slug)
		FROM categories c LEFT JOIN categories p ON p.id = c.parent_id
		UNION ALL
		SELECT concat_ws('|', 'tag', slug, name) FROM tags
		UNION ALL
		SELECT concat_ws('|', 'series', s.slug, s.name, s.description, m.key) FROM series s LEFT JOIN media m ON m.id = s.cover_media_id
		UNION ALL
		SELECT concat_ws('|', 'navigation', n.label, n.url, n.icon, n.sort, '^' || p.label)
		FROM navigations n LEFT JOIN navigations p ON p.id = n.parent_id
		UNION ALL
		SELECT concat_ws('|', 'post', p.number, p.slug, p.title, p.summary, p.status, p.visibility, u.nickname, u.avatar_key, c.slug,
			s.slug, p.series_position, m.key, p.content_md, p.content_html, p.toc, p.reading_minutes, p.published_at, p.updated_at,
			p.content_hash = encode(sha256(convert_to(p.content_md, 'UTF8')), 'hex'),
			(SELECT string_agg(t.slug, ',' ORDER BY t.slug) FROM post_tags pt JOIN tags t ON t.id = pt.tag_id WHERE pt.post_id = p.id))
		FROM posts p JOIN users u ON u.id = p.author_id JOIN categories c ON c.id = p.category_id
		LEFT JOIN series s ON s.id = p.series_id LEFT JOIN media m ON m.id = p.cover_media_id
		ORDER BY 1`)
	// 원문에는 가짜 서버의 주소가 있고, 그 주소는 시험마다 다르다
	for i := range list {
		list[i] = strings.ReplaceAll(list[i], f.source.URL, "{directus}")
	}
	return list
}

func sameRows(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s\n got\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

type item = directustest.Item

func link(field, id string) []any { return []any{map[string]any{field: id}} }

func (f *fixture) remove(collection string, ids ...string) {
	f.source.Edit(collection, func(items []item) []item {
		return slices.DeleteFunc(items, func(i item) bool { return slices.Contains(ids, i["id"].(string)) })
	})
}

func (f *fixture) add(collection string, added item) {
	added["blog_id"] = "blog-1"
	f.source.Edit(collection, func(items []item) []item { return append(items, added) })
}

// 무엇을 고치든 다시 가져온 결과는 빈 DB에 처음 가져온 것과 같아야 한다.
// 버전은 밖에 보이는 것이 달라졌을 때만 하나 오르고, 한 번 더 돌리면 아무것도 바뀌지 않는다.
func TestRerunConverges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		hidden bool // 밖에 보이는 것이 달라지지 않는다
		edit   func(*testing.T, *fixture)
	}{
		{"글을 고침", false, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-1", "title", "고친 제목")
			f.source.Set("posts", "post-1", "summary", nil)
			f.source.Set("posts", "post-1", "content", "새 본문\n\n## 새 제목")
			f.source.Set("posts", "post-1", "updated_at", "2025-05-01T00:00:00")
		}},
		{"글의 slug를 바꿈", false, func(_ *testing.T, f *fixture) { f.source.Set("posts", "post-1", "slug", "새-주소") }},
		{"고친 때만 바뀜", false, func(_ *testing.T, f *fixture) { f.source.Set("posts", "post-1", "updated_at", "2025-05-01T00:00:00") }},
		{"표지를 뺌", false, func(_ *testing.T, f *fixture) { f.source.Set("posts", "post-1", "thumbnail", nil) }},
		{"시리즈에서 뺌", false, func(_ *testing.T, f *fixture) { f.source.Set("posts", "post-2", "series", []any{}) }},
		{"시리즈의 순서가 바뀜", false, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-2", "published_at", "2025-03-09T00:00:00")
		}},
		{"시리즈를 지움", false, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-1", "series", []any{})
			f.source.Set("posts", "post-2", "series", []any{})
			f.remove("series", "series-1")
		}},
		{"새 시리즈로 옮김", false, func(_ *testing.T, f *fixture) {
			f.add("series", item{"id": "series-2", "slug": "second", "name": "둘째 걸음"})
			f.source.Set("posts", "post-2", "series", link("series_id", "series-2"))
		}},
		{"두 시리즈의 이름과 글을 서로 바꿈", false, func(t *testing.T, f *fixture) {
			f.add("series", item{"id": "series-2", "slug": "second", "name": "둘째 걸음"})
			f.source.Set("posts", "post-2", "series", link("series_id", "series-2"))
			f.run(t)
			f.source.Set("series", "series-1", "slug", "second")
			f.source.Set("series", "series-2", "slug", "first-steps")
			f.source.Set("posts", "post-1", "series", link("series_id", "series-2"))
			f.source.Set("posts", "post-2", "series", link("series_id", "series-1"))
		}},
		{"시리즈를 지우고 같은 slug로 다시 만듦", false, func(_ *testing.T, f *fixture) {
			f.remove("series", "series-1")
			f.add("series", item{"id": "series-9", "slug": "first-steps", "name": "다시 만든 시리즈"})
			f.source.Set("posts", "post-1", "series", link("series_id", "series-9"))
			f.source.Set("posts", "post-2", "series", link("series_id", "series-9"))
		}},
		{"카테고리의 상위와 하위가 뒤집힘", false, func(_ *testing.T, f *fixture) {
			f.source.Set("categories", "category-child", "parent_id", nil)
			f.source.Set("categories", "category-root", "parent_id", "category-child")
		}},
		{"카테고리의 이름과 slug를 서로 바꿈", false, func(_ *testing.T, f *fixture) {
			f.source.Set("categories", "category-child", "slug", "language")
			f.source.Set("categories", "category-child", "name", "언어")
			f.source.Set("categories", "category-root", "slug", "go")
			f.source.Set("categories", "category-root", "name", "Go")
		}},
		{"상위 카테고리를 지우고 그 slug를 하위가 씀", false, func(_ *testing.T, f *fixture) {
			f.remove("categories", "category-root")
			f.source.Set("categories", "category-child", "parent_id", nil)
			f.source.Set("categories", "category-child", "slug", "language")
		}},
		{"카테고리의 순서와 아이콘", false, func(_ *testing.T, f *fixture) {
			f.source.Set("categories", "category-root", "sort_order", nil)
			f.source.Set("categories", "category-root", "icon", "mdi:code")
		}},
		{"글에서 태그를 뺌", false, func(_ *testing.T, f *fixture) { f.source.Set("posts", "post-1", "tags", link("tags_id", "tag-2")) }},
		{"지운 태그의 slug를 다른 태그가 씀", false, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-1", "tags", link("tags_id", "tag-2"))
			f.remove("tags", "tag-1")
			f.source.Set("tags", "tag-2", "slug", "intro")
		}},
		{"내비게이션의 상위와 하위가 뒤집힘", false, func(_ *testing.T, f *fixture) {
			f.source.Set("navigations", "nav-child", "parent_id", nil)
			f.source.Set("navigations", "nav-root", "parent_id", "nav-child")
		}},
		{"상위 내비게이션만 지움", false, func(_ *testing.T, f *fixture) {
			f.source.Set("navigations", "nav-child", "parent_id", nil)
			f.remove("navigations", "nav-root")
		}},
		{"같은 식별자의 이미지를 바꿈", false, func(t *testing.T, f *fixture) {
			f.source.SetAsset("asset-wide", directustest.PNG(t, 800, 600))
			f.source.SetAsset("asset-moving", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="7" height="9"/>`))
		}},
		{"글쓴이의 이름과 사진", false, func(t *testing.T, f *fixture) {
			f.source.Set("users", "user-1", "nickname", nil)
			f.source.SetAsset("asset-avatar", directustest.PNG(t, 500, 500))
		}},
		{"블로그와 라이선스", false, func(_ *testing.T, f *fixture) {
			f.source.Set("blogs", "blog-1", "name", "새 이름")
			f.source.Set("blog_settings", "settings-1", "change_content", nil)
			f.source.Set("blog_settings", "settings-1", "license_note", "")
		}},
		{"라이선스 설정을 지움", false, func(_ *testing.T, f *fixture) { f.remove("blog_settings", "settings-1") }},
		{"초안을 발행함", false, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-5", "status", "published")
			f.source.Set("posts", "post-5", "published_at", "2025-02-01T00:00:00")
			f.source.Set("posts", "post-5", "categories", link("categories_id", "category-root"))
			f.source.Set("posts", "post-5", "series", link("series_id", "series-1"))
		}},
		{"카테고리를 지우고 같은 slug로 다시 만듦", false, func(_ *testing.T, f *fixture) {
			f.source.Set("categories", "category-child", "name", "다시 만든 분류")
			f.source.Set("categories", "category-child", "id", "category-9")
			for _, id := range []string{"post-1", "post-2", "post-3", "post-4"} {
				f.source.Set("posts", id, "categories", link("categories_id", "category-9"))
			}
		}},

		{"고친 것 없음", true, func(*testing.T, *fixture) {}},
		// 새 번호를 정할 때 쓰는 값만 바뀐다
		{"초안이 늘어남", true, func(_ *testing.T, f *fixture) {
			f.add("posts", item{"id": "post-6", "author_id": "user-1", "post_idx": 9, "slug": "x", "title": "x", "status": "draft"})
		}},
		{"숨긴 글과 쓰지 않는 태그를 고침", true, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-3", "title", "아직 숨긴 글")
			f.source.Set("tags", "tag-unused", "name", "여전히 쓰지 않는 태그")
		}},
		{"다른 블로그를 고침", true, func(_ *testing.T, f *fixture) {
			f.source.Set("posts", "post-other", "title", "다른 블로그의 새 제목")
			f.source.Set("categories", "category-other", "name", "다른 이름")
		}},
		{"내용이 같은 파일로 바꿈", true, func(t *testing.T, f *fixture) {
			f.source.SetAsset("asset-copy", directustest.PNG(t, 1000, 500))
			f.source.Set("series", "series-1", "thumbnail", "asset-copy")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.run(t)
			tt.edit(t, f)
			version := f.query(t, `SELECT content_version::text FROM blogs`)[0]
			before := f.published(t)

			report := f.run(t)
			if report.Changed == tt.hidden || fmt.Sprint(report.ContentVersion) != map[bool]string{true: version, false: next(version)}[tt.hidden] {
				t.Errorf("changed = %v, content version = %d after %s", report.Changed, report.ContentVersion, version)
			}
			if changed := !slices.Equal(f.published(t), before); changed == tt.hidden && tt.name != "초안이 늘어남" {
				t.Errorf("published content changed = %v", changed)
			}
			fresh := setup(t)
			tt.edit(t, fresh)
			fresh.run(t)
			sameRows(t, "import again vs import from scratch", f.published(t), fresh.published(t))

			rows := f.snapshot(t, "sample")
			if again := f.run(t); again.Changed || again.Uploaded != 0 || again.ContentVersion != report.ContentVersion {
				t.Errorf("third run = %+v", again)
			}
			sameRows(t, "rows after the third run", f.snapshot(t, "sample"), rows)
		})
	}
}

func next(version string) string {
	var n int
	_, _ = fmt.Sscan(version, &n)
	return fmt.Sprint(n + 1)
}

// 글의 행과 번호는 slug가 바뀌어도 그대로다. 글은 번호로 찾으므로 옛 주소도 계속 이 글로 온다.
func TestRerunKeepsPostID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	sql := `SELECT concat_ws('|', id, number) FROM posts ORDER BY id`
	before := f.query(t, sql)
	f.source.Set("posts", "post-1", "slug", "새-주소")
	f.run(t)
	f.expect(t, sql, before...)
}

// 공개를 그만둔 글은 어떤 값으로 바뀌었든 내려가고, 숨긴 뒤에 고친 내용은 DB에도 저장소에도 들어오지 않는다.
// 다시 공개하면 처음부터 공개였던 것과 같아진다.
func TestHiddenPost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, field string
		value       any
	}{
		{"protected", "visibility", "protected"},
		{"모르는 공개 범위", "visibility", "friends"},
		{"빈 공개 범위", "visibility", ""},
		{"공개 범위 없음", "visibility", nil},
		{"초안", "status", "draft"},
		{"모르는 상태", "status", "scheduled"},
		{"상태 없음", "status", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.run(t)
			f.source.SetAsset("asset-secret", directustest.PNG(t, 77, 77))
			f.source.Set("posts", "post-2", tt.field, tt.value)
			f.source.Set("posts", "post-2", "title", "숨긴 비밀")
			f.source.Set("posts", "post-2", "content", "숨긴 비밀\n\n![]("+f.source.URL+"/assets/asset-secret)")
			f.source.Requests()

			report := f.run(t)
			if !slices.Equal(report.HiddenPosts, []int64{2}) || report.ContentVersion != 2 || len(report.MissingPosts) != 0 {
				t.Errorf("report = %+v", report)
			}
			f.expect(t, `SELECT concat_ws('|', number, status, series_position) FROM posts ORDER BY number`, "1|published|1", "2|draft")
			if rows := strings.Join(f.snapshot(t, "sample"), "\n"); strings.Contains(rows, "숨긴 비밀") || strings.Contains(rows, "asset-secret") {
				t.Errorf("the hidden content was stored:\n%s", rows)
			}
			if requests := strings.Join(f.source.Requests(), "\n"); strings.Contains(requests, "asset-secret") {
				t.Errorf("the hidden image was read:\n%s", requests)
			}
			if again := f.run(t); again.Changed || again.ContentVersion != 2 {
				t.Errorf("second run after hiding = %+v", again)
			}

			f.source.Set("posts", "post-2", "status", "published")
			f.source.Set("posts", "post-2", "visibility", "public")
			if back := f.run(t); back.ContentVersion != 3 || back.Posts.Updated != 2 {
				t.Errorf("run after publishing again = %+v", back)
			}
			fresh := setup(t)
			fresh.source.SetAsset("asset-secret", directustest.PNG(t, 77, 77))
			fresh.source.Set("posts", "post-2", "title", "숨긴 비밀")
			fresh.source.Set("posts", "post-2", "content", "숨긴 비밀\n\n![]("+fresh.source.URL+"/assets/asset-secret)")
			fresh.run(t)
			sameRows(t, "published again vs never hidden", f.published(t), fresh.published(t))
		})
	}
}

// 지우고 같은 번호로 다시 만든 글이 비공개면 옛 글도 내려야 한다. 내리지 않으면 Directus에서 숨긴 번호의 글이 계속 공개된다.
func TestHiddenPostWithNewID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.source.Set("posts", "post-2", "visibility", "protected")
	f.source.Set("posts", "post-2", "id", "post-9")
	report := f.run(t)
	f.expect(t, `SELECT status FROM posts WHERE number = 2`, "draft")
	if !slices.Equal(report.HiddenPosts, []int64{2}) {
		t.Errorf("hidden = %v, missing = %v", report.HiddenPosts, report.MissingPosts)
	}
}

// 내린 글이 쓰던 태그는 남지만 Directus에서 사라진 것은 아니다. 사라졌다고 알리면 없는 문제를 찾게 된다.
func TestHiddenPostKeepsTagQuietly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.source.Set("posts", "post-1", "visibility", "protected")
	report := f.run(t)
	f.expect(t, `SELECT slug FROM tags ORDER BY slug`, "image", "intro")
	if len(report.Kept) != 0 {
		t.Errorf("kept = %q, but it is still in directus", report.Kept)
	}
}

// 번호가 같아도 식별자가 다르면 다른 글이다. 덮어쓰면 옛 글을 되찾을 수 없으므로 사람이 정하게 한다.
func TestPostNumberTakenByNewPost(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	before := f.snapshot(t, "sample")
	f.source.Set("posts", "post-2", "title", "다시 만든 글")
	f.source.Set("posts", "post-2", "id", "post-9")
	_, err := f.importer.Run(t.Context(), "sample")
	problems, ok := errors.AsType[*importer.ProblemsError](err)
	if !ok || len(problems.Problems) != 1 || !strings.Contains(problems.Problems[0], "post 2: already used") || !strings.Contains(problems.Problems[0], "directus id post-2") {
		t.Errorf("Run() error = %v", err)
	}
	sameRows(t, "rows", f.snapshot(t, "sample"), before)
}

// 남길 카테고리의 상위는 Directus에서 바뀐 뒤의 것이다. 옛 상위까지 남기면 다음 실행에서야 지워져 버전이 또 오른다.
func TestKeptCategoryWithNewParent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.remove("posts", "post-2")
	f.source.Set("categories", "category-child", "parent_id", nil)
	f.remove("categories", "category-root")
	if report := f.run(t); report.Categories.Removed != 1 || len(report.Kept) != 0 || report.ContentVersion != 2 {
		t.Errorf("report = %+v", report)
	}
	f.expect(t, `SELECT slug FROM categories`, "go")
	if report := f.run(t); report.Changed || report.ContentVersion != 2 {
		t.Errorf("second run = %+v", report)
	}
}

// 사라진 글은 지우지도 고치지도 않고, 돌아오면 같은 행을 쓴다.
func TestMissingPosts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	before := f.snapshot(t, "sample")
	var gone []item
	f.source.Edit("posts", func(items []item) []item { gone = items; return nil })
	for range 2 {
		if report := f.run(t); report.Changed || !slices.Equal(report.MissingPosts, []int64{1, 2}) {
			t.Errorf("report = %+v", report)
		}
		sameRows(t, "rows after every post vanished", f.snapshot(t, "sample"), before)
	}
	f.source.Edit("posts", func([]item) []item { return gone })
	if report := f.run(t); report.Changed || len(report.MissingPosts) != 0 {
		t.Errorf("report = %+v", report)
	}
	sameRows(t, "rows after the posts came back", f.snapshot(t, "sample"), before)
}

// 남겨 둔 글이 쓰던 이름이나 번호를 다른 것이 가져가도 가져오기가 DB 오류로 막히면 안 된다.
// 막으려면 무엇을 고쳐야 하는지 알려 줘야 한다.
func TestRerunNameTakenFromLeftPost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(*fixture)
		want []string
	}{
		{"태그", func(f *fixture) {
			f.remove("tags", "tag-1")
			f.source.Set("posts", "post-1", "tags", []any{})
			f.source.Set("tags", "tag-2", "slug", "intro")
		}, []string{"tag intro: already used", "directus id tag-1"}},
		{"Directus에 있지만 숨긴 글만 쓰는 태그", func(f *fixture) {
			f.source.Set("tags", "tag-1", "slug", "renamed")
			f.source.Set("tags", "tag-2", "slug", "intro")
		}, []string{"tag intro: already used"}},
		{"카테고리", func(f *fixture) {
			f.remove("categories", "category-child")
			f.source.Set("categories", "category-root", "slug", "go")
			for _, id := range []string{"post-1", "post-2", "post-3", "post-4"} {
				f.source.Set("posts", id, "categories", link("categories_id", "category-root"))
			}
		}, []string{"category go: already used"}},
		{"글 번호", func(f *fixture) {
			f.source.Set("posts", "post-1", "post_idx", 2)
			f.source.Set("posts", "post-2", "post_idx", 1)
		}, []string{"post 1: already used", "directus id post-1"}},
		{"여러 곳을 한 번에", func(f *fixture) {
			f.source.Set("posts", "post-1", "post_idx", 2)
			f.source.Set("posts", "post-2", "post_idx", 1)
			f.remove("tags", "tag-1")
			f.source.Set("posts", "post-1", "tags", []any{})
			f.source.Set("tags", "tag-2", "slug", "intro")
		}, []string{"2 problem(s)", "post 1: already used", "tag intro: already used"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.run(t)
			f.source.Set("posts", "post-1", "visibility", "protected")
			tt.edit(f)
			before := f.snapshot(t, "sample")
			_, err := f.importer.Run(t.Context(), "sample")
			if _, ok := errors.AsType[*importer.ProblemsError](err); !ok {
				t.Fatalf("Run() error = %v", err)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not contain %q: %v", want, err)
				}
			}
			sameRows(t, "rows", f.snapshot(t, "sample"), before)
		})
	}
}

// 가져오기로 만들지 않은 것은 지우거나 덮어쓰지 않는다.
func TestRerunKeepsNativeRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.exec(t, `INSERT INTO categories (blog_id, slug, name, sort) VALUES (1, 'native', '직접 만든 분류', 0);
		INSERT INTO tags (blog_id, slug, name) VALUES (1, 'native', '직접 만든 태그');
		INSERT INTO categories (blog_id, parent_id, slug, name, sort)
			SELECT 1, id, 'native-child', '직접 만든 하위 분류', 0 FROM categories WHERE slug = 'language';
		INSERT INTO navigations (blog_id, label, sort) VALUES (1, '직접 만든 링크', 0);
		INSERT INTO posts (blog_id, number, slug, title, status, visibility, author_id, category_id, content_md, content_html, toc,
			reading_minutes, content_hash, updated_at)
		SELECT 1, 6, 'native', '직접 쓴 글', 'draft', 'public', author_id, category_id, '직접 쓴 본문', '', '[]', 1, 'x', now()
		FROM posts WHERE number = 1`)
	native := `SELECT to_jsonb(x)::text FROM categories x WHERE slug LIKE 'native%' UNION ALL
		SELECT to_jsonb(x)::text FROM tags x WHERE slug = 'native' UNION ALL
		SELECT to_jsonb(x)::text FROM navigations x WHERE label = '직접 만든 링크' UNION ALL
		SELECT to_jsonb(x)::text FROM posts x WHERE number = 6`
	before := f.query(t, native)

	f.source.Set("posts", "post-1", "title", "고친 제목")
	// 가져온 상위 카테고리가 사라져도 그 아래에 직접 만든 것이 있으면 상위도 남는다
	f.source.Set("categories", "category-child", "parent_id", nil)
	f.remove("categories", "category-root")
	if report := f.run(t); len(report.MissingPosts) != 0 || !slices.Equal(report.Kept, []string{"category language"}) {
		t.Errorf("missing = %v, kept = %q", report.MissingPosts, report.Kept)
	}
	f.expect(t, native, before...)

	// Directus에서도 같은 번호를 썼으면 어느 쪽이 맞는지 사람이 정해야 한다
	f.add("posts", item{
		"id": "post-6", "author_id": "user-1", "post_idx": 6, "slug": "new", "title": "Directus의 새 글", "content": "새 글",
		"status": "published", "visibility": "public", "published_at": "2025-04-01T00:00:00", "updated_at": nil,
		"categories": link("categories_id", "category-child"),
	})
	_, err := f.importer.Run(t.Context(), "sample")
	if _, ok := errors.AsType[*importer.ProblemsError](err); !ok || !strings.Contains(err.Error(), "post 6: already used by another post that stays in blogd (written in blogd)") {
		t.Errorf("Run() error = %v, want a problem about post 6", err)
	}
	f.expect(t, native, before...)
}

// blogd에서 직접 만든 분류는 slug가 같아도 가져온 것으로 덮어쓰지 않는다.
func TestRerunKeepsNativeNames(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.exec(t, `INSERT INTO categories (blog_id, slug, name, sort) VALUES (1, 'native', '직접 만든 분류', 0);
		INSERT INTO tags (blog_id, slug, name) VALUES (1, 'native', '직접 만든 태그');
		INSERT INTO series (blog_id, slug, name, description) VALUES (1, 'native', '직접 만든 시리즈', '')`)
	before := f.snapshot(t, "sample")
	f.add("categories", item{"id": "category-9", "slug": "native", "name": "Directus의 분류"})
	f.add("series", item{"id": "series-9", "slug": "native", "name": "Directus의 시리즈"})
	f.add("tags", item{"id": "tag-9", "slug": "native", "name": "Directus의 태그"})
	f.source.Set("posts", "post-2", "tags", link("tags_id", "tag-9"))
	_, err := f.importer.Run(t.Context(), "sample")
	problems, ok := errors.AsType[*importer.ProblemsError](err)
	if !ok || !slices.Equal(problems.Problems, []string{
		"category native: already used by another category that stays in blogd (written in blogd)",
		"tag native: already used by another tag that stays in blogd (written in blogd)",
		"series native: already used by another series that stays in blogd (written in blogd)",
	}) {
		t.Errorf("Run() error = %v", err)
	}
	sameRows(t, "rows", f.snapshot(t, "sample"), before)
}

// 완전히 지운 번호는 계속 410이어야 한다. 아무것도 쓰지 않고 어느 번호인지 알린다.
func TestTombstonedNumber(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.exec(t, `DELETE FROM posts WHERE number = 2; INSERT INTO post_tombstones VALUES (1, 2, now())`)
	before := f.snapshot(t, "sample")
	f.source.Set("posts", "post-1", "title", "고친 제목")
	_, err := f.importer.Run(t.Context(), "sample")
	problems, ok := errors.AsType[*importer.ProblemsError](err)
	if !ok || len(problems.Problems) != 1 || !strings.Contains(problems.Problems[0], "post 2") {
		t.Errorf("Run() error = %v", err)
	}
	sameRows(t, "rows", f.snapshot(t, "sample"), before)
}

// 번호는 줄어들지 않는다. 큰 번호의 글이 사라져도 그 번호를 새 글에 다시 쓰지 않는다.
func TestNextPostNumber(t *testing.T) {
	t.Parallel()
	f := setup(t)
	next := `SELECT next_post_number::text FROM blogs`
	f.source.Set("posts", "post-5", "post_idx", 40)
	f.run(t)
	f.expect(t, next, "41")
	f.remove("posts", "post-5")
	f.run(t)
	f.expect(t, next, "41")
}

// content_md도 공개 API로 나간다(ARCHITECTURE.md 2절). Directus를 내린 뒤에도 쓸 수 있어야 한다.
func TestMarkdownHasNoDirectusURL(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.run(t)
	f.expect(t, `SELECT number::text FROM posts WHERE strpos(content_md, '`+f.source.URL+`') > 0 ORDER BY number`)
	// 작성자가 정한 크기는 남는다. 편집기가 이 원문을 다시 렌더링한다
	md := f.query(t, `SELECT content_md FROM posts WHERE number = 1`)[0]
	images := regexp.MustCompile(`!\[([^\]]*)\]\(https://media\.example\.com/(blogs/1/\w+\.\w+)(\?width=120)?\)`).FindAllStringSubmatch(md, -1)
	if len(images) != 3 || images[2][1] != "작게 보이는 그림" || images[2][3] == "" {
		t.Errorf("images = %q in\n%s", images, md)
	}
	for _, image := range images {
		f.expect(t, `SELECT key FROM media WHERE key = '`+image[2]+`'`, image[2])
	}
}

// 이미지를 어떻게 적었든 원문의 주소를 바꾸고, 바꾼 원문은 같은 본문이 된다.
func TestMarkdownImageForms(t *testing.T) {
	t.Parallel()
	f := setup(t)
	upper := strings.Replace(f.source.URL, "http://", "HTTP://", 1)
	f.source.Set("posts", "post-1", "content", strings.ReplaceAll(`가 ![](<{directus}/assets/asset-small?width=40> "제목") 나

![이름][그림] ![][그림]

![]({directus}/assets/asset-small/a&b.png?width=120&fit=cover) ![]({directus}/assets/asset-small/a&amp;b.png?width=120&amp;fit=cover)

![]({directus}/assets/asset-wide/name.png?height=50&fit=cover)![]({upper}/assets/asset-vector.svg#x)

[그림]: {directus}/assets/asset-small.png`, "{directus}", f.source.URL))
	f.source.Edit("posts", func(items []item) []item {
		for _, i := range items {
			if i["id"] == "post-1" {
				i["content"] = strings.ReplaceAll(i["content"].(string), "{upper}", upper)
			}
		}
		return items
	})
	f.run(t)
	md := f.query(t, `SELECT content_md FROM posts WHERE number = 1`)[0]
	md = regexp.MustCompile(`https://media\.example\.com/blogs/1/\w+`).ReplaceAllString(md, "{media}")
	want := `가 ![](<{media}.png?width=40> "제목") 나

![이름][그림] ![][그림]

![]({media}.png?width=120&fit=cover) ![]({media}.png?width=120&amp;fit=cover)

![]({media}.png?height=50&fit=cover)![]({media}.svg#x)

[그림]: {media}.png`
	if md != want {
		t.Errorf("markdown\n%s\nwant\n%s", md, want)
	}
	if html := f.query(t, `SELECT content_html FROM posts WHERE number = 1`)[0]; strings.Count(html, `width="120"`) != 2 {
		t.Errorf("sizes are lost:\n%s", html)
	}
}
