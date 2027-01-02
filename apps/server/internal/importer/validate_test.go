package importer

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
)

func ptr[T any](v T) *T { return &v }

// source는 문제가 없는 원본이다. 경우마다 한 곳만 망가뜨린다.
func source() directus.Content {
	at := directus.Time{Time: time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)}
	category := []struct {
		ID *string `json:"categories_id"`
	}{{ptr("c")}}
	return directus.Content{
		Blog:       directus.Blog{ID: "b", Slug: "sample", Name: "예시", URL: ptr("https://blog.example.com/")},
		Users:      []directus.User{{ID: "u", Nickname: ptr("달토끼")}},
		Categories: []directus.Category{{ID: "c", Slug: "go", Name: "Go"}},
		Tags:       []directus.Tag{{ID: "t", Slug: "intro", Name: "소개"}},
		Series:     []directus.Series{{ID: "s", Slug: "first", Name: "첫 걸음"}},
		Posts: []directus.Post{
			{
				ID: "p1", AuthorID: ptr("u"), Number: 1, Slug: "a", Title: "A", Content: ptr("본문"),
				Status: "published", Visibility: ptr("public"), PublishedAt: at, UpdatedAt: at, Categories: category,
			},
			{
				ID: "p2", AuthorID: ptr("u"), Number: 2, Slug: "b", Title: "B", Content: ptr("본문"),
				Status: "published", Visibility: ptr("public"), PublishedAt: at, Categories: category,
			},
		},
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(*directus.Content)
		want []string
	}{
		{"문제 없음", func(*directus.Content) {}, nil},
		// 글은 번호로 찾으므로 slug는 겹쳐도 된다
		{"글 slug가 겹침", func(c *directus.Content) { c.Posts[1].Slug = "a" }, nil},
		{"글 번호가 겹침", func(c *directus.Content) { c.Posts[1].Number = 1 }, []string{`post number "1" is used twice`}},
		{"글 번호가 0", func(c *directus.Content) { c.Posts[1].Number = 0 }, []string{"invalid number"}},
		{"발행한 때가 없음", func(c *directus.Content) { c.Posts[1].PublishedAt = directus.Time{} }, []string{"without published_at"}},
		{"제목이 없음", func(c *directus.Content) { c.Posts[1].Title = "" }, []string{"no slug or title"}},
		{"글쓴이를 못 읽음", func(c *directus.Content) { c.Users = nil }, []string{"post 1: author", "post 2: author"}},
		{"카테고리 없음", func(c *directus.Content) { c.Posts[1].Categories = nil }, []string{"has 0 categories"}},
		{"카테고리 둘", func(c *directus.Content) {
			c.Posts[1].Categories = append(slices.Clone(c.Posts[1].Categories), c.Posts[1].Categories...)
		}, []string{"has 2 categories"}},
		{
			"다른 블로그의 카테고리", func(c *directus.Content) { c.Posts[1].Categories[0].ID = ptr("other") },
			[]string{"post 1: category is not in this blog", "post 2: category is not in this blog"},
		},
		{
			"끊어진 카테고리 연결", func(c *directus.Content) { c.Posts[0].Categories[0].ID = nil },
			[]string{"post 1: category is not", "post 2: category is not"},
		},
		{"카테고리 slug가 겹침", func(c *directus.Content) {
			c.Categories = append(c.Categories, directus.Category{ID: "c2", Slug: "go", Name: "또 Go"})
		}, []string{`category slug "go" is used twice`}},
		{"시리즈 slug가 겹치거나 빔", func(c *directus.Content) {
			c.Series = append(c.Series, directus.Series{ID: "s2", Slug: "first"}, directus.Series{ID: "s3"})
		}, []string{`series slug "first" is used twice`, "series slug is empty"}},
		{
			"자기가 상위인 카테고리", func(c *directus.Content) { c.Categories[0].ParentID = ptr("c") },
			[]string{`category "go": parent is missing or circular`},
		},
		{"카테고리 셋이 도는 것", func(c *directus.Content) {
			c.Categories = append(c.Categories,
				directus.Category{ID: "x", Slug: "x", ParentID: ptr("z")},
				directus.Category{ID: "y", Slug: "y", ParentID: ptr("x")},
				directus.Category{ID: "z", Slug: "z", ParentID: ptr("y")})
		}, []string{`category "x"`, `category "y"`, `category "z"`}},
		{"없는 상위 아래의 하위", func(c *directus.Content) {
			c.Navigations = []directus.Navigation{{ID: "n1", Label: "아래", ParentID: ptr("n2")}, {ID: "n2", Label: "위", ParentID: ptr("gone")}}
		}, []string{`navigation "아래"`, `navigation "위"`}},
		{"내비게이션 주소", func(c *directus.Content) {
			c.Navigations = []directus.Navigation{
				{ID: "n1", Label: "묶음"},
				{ID: "n2", Label: "나쁜 링크", URL: ptr("javascript:alert(1)")},
				{ID: "n3", Label: "좋은 링크", URL: ptr("/tags")},
			}
		}, []string{`navigation "나쁜 링크": url must be`}},
		{"블로그 주소 없음", func(c *directus.Content) { c.Blog.URL = nil }, []string{"no url"}},
		{
			"모르는 라이선스", func(c *directus.Content) { c.Settings = &directus.Settings{ChangeContent: ptr("maybe")} },
			[]string{`unknown change_content "maybe"`},
		},
		// 가져오지 않는 글의 문제로 막지 않는다
		{"초안의 문제", func(c *directus.Content) {
			c.Posts = append(c.Posts, directus.Post{ID: "p3", Number: 2, Status: "draft"})
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			content := source()
			tt.edit(&content)
			_, problems := validate(content)
			ok := len(problems) == len(tt.want)
			for i := range min(len(problems), len(tt.want)) {
				ok = ok && strings.Contains(problems[i], tt.want[i])
			}
			if !ok {
				t.Errorf("problems = %q, want %q", problems, tt.want)
			}
		})
	}
}

// 공개라고 정확히 적힌 글만 가져온다. 모르는 값을 공개로 읽으면 숨긴 글이 새어 나간다.
func TestValidateVisibility(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"published", "draft", "archived", "deleted", "Published", "published ", ""} {
		for _, visibility := range []*string{ptr("public"), ptr("protected"), ptr("private"), ptr("unlisted"), ptr("PUBLIC"), ptr(""), nil} {
			content := source()
			content.Posts[0].Status, content.Posts[0].Visibility = status, visibility
			got, problems := validate(content)
			want := 1
			if status == "published" && deref(visibility) == "public" {
				want = 2
			}
			if len(problems) != 0 || len(got.posts) != want || len(got.posts)+len(got.skipped) != 2 {
				t.Errorf("%q, %q: %d posts, %d skipped, problems %q", status, deref(visibility), len(got.posts), len(got.skipped), problems)
			}
		}
	}
}

// 고친 때가 없으면 발행한 때를 쓰고, 상위는 몇 단계든 하위보다 먼저 나온다.
func TestValidateFills(t *testing.T) {
	t.Parallel()
	in := source()
	in.Categories = append(in.Categories,
		directus.Category{ID: "3", Slug: "3", ParentID: ptr("2")},
		directus.Category{ID: "2", Slug: "2", ParentID: ptr("1")},
		directus.Category{ID: "1", Slug: "1"})
	got, problems := validate(in)
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	if p := got.posts[1]; p.UpdatedAt != p.PublishedAt || p.UpdatedAt.IsZero() {
		t.Errorf("updated at = %v, want %v", p.UpdatedAt, p.PublishedAt)
	}
	var order []string
	for _, c := range got.categories {
		order = append(order, c.ID)
	}
	if !slices.Equal(order, []string{"c", "1", "2", "3"}) {
		t.Errorf("order = %q", order)
	}
	if got.blog.PublicUrl != "https://blog.example.com" || got.blog.ChangePolicy != "noDerivative" || got.blog.CclEnabled {
		t.Errorf("blog = %+v", got.blog)
	}
}

func TestValidLink(t *testing.T) {
	t.Parallel()
	for link, want := range map[string]bool{
		"": true, "/posts": true, "about#me": true, "https://git.example.com/a?b=c": true, "HTTP://example.com": true, "mailto:me@example.com": true,
		"javascript:alert(1)": false, "JavaScript:alert(1)": false, " javascript:alert(1)": false, "java\nscript:alert(1)": false,
		"data:text/html,x": false, "vbscript:x": false, "ftp://example.com": false,
	} {
		if got := validLink(link); got != want {
			t.Errorf("validLink(%q) = %v", link, got)
		}
	}
}
