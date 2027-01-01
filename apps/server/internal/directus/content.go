package directus

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Time은 Directus의 날짜다. Directus는 저장한 값에 시간대를 붙이지 않고 준다.
type Time struct{ time.Time }

// kst는 시간대가 없는 값을 읽는 기준이다. 지금 사이트의 화면과 RSS가 이렇게 읽고,
// 글을 만든 때도 그 글에 쓴 파일을 올린 때(이 값에는 UTC라고 적혀 있다)와 한국 시간일 때만 맞는다.
var kst = time.FixedZone("KST", 9*60*60)

// UnmarshalJSON은 시간대가 있으면 그대로, 없으면 한국 시간으로 읽는다. null과 빈 값은 0이 된다.
func (t *Time) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" {
		t.Time = time.Time{}
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		parsed, err = time.ParseInLocation("2006-01-02T15:04:05", s, kst)
	}
	if err != nil {
		return fmt.Errorf("parse time %q: %w", s, err)
	}
	t.Time = parsed.UTC()
	return nil
}

// Blog은 blogs의 한 줄이다.
type Blog struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	URL         *string `json:"url"`
}

// Settings는 블로그의 라이선스 설정이다.
type Settings struct {
	AllowCCL        bool    `json:"allow_ccl"`
	AllowCommercial bool    `json:"allow_commercial"`
	ChangeContent   *string `json:"change_content"`
	LicenseNote     *string `json:"license_note"`
}

// User는 글을 쓴 사람이다.
type User struct {
	ID        string  `json:"id"`
	Nickname  *string `json:"nickname"`
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	Avatar    *string `json:"avatar"`
}

// Category는 상위가 있을 수 있는 분류다.
type Category struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Icon     *string `json:"icon"`
	Sort     *int32  `json:"sort_order"`
}

// Tag는 글에 여러 개 붙는 이름이다.
type Tag struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Series는 이어지는 글의 묶음이다.
type Series struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Thumbnail   *string `json:"thumbnail"`
}

// Navigation은 사이드바의 링크다. 하위가 있는 항목은 URL이 없다.
type Navigation struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Label    string  `json:"label"`
	URL      *string `json:"url"`
	Icon     *string `json:"icon"`
	Sort     *int32  `json:"sort_order"`
}

// Post는 글 하나다. 분류는 연결 테이블로 이어져 있어 여러 개일 수 있다.
type Post struct {
	ID          string  `json:"id"`
	AuthorID    *string `json:"author_id"`
	Number      int64   `json:"post_idx"`
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	Summary     *string `json:"summary"`
	Content     *string `json:"content"`
	Thumbnail   *string `json:"thumbnail"`
	Status      string  `json:"status"`
	Visibility  *string `json:"visibility"`
	PublishedAt Time    `json:"published_at"`
	UpdatedAt   Time    `json:"updated_at"`
	Categories  []struct {
		ID *string `json:"categories_id"`
	} `json:"categories"`
	Tags []struct {
		ID *string `json:"tags_id"`
	} `json:"tags"`
	Series []struct {
		ID *string `json:"series_id"`
	} `json:"series"`
}

// Content는 블로그 하나의 내용 전부다. 글은 상태와 공개 범위를 가리지 않고 담는다.
type Content struct {
	Blog Blog
	// Settings는 설정이 없는 블로그에서 nil이다.
	Settings    *Settings
	Users       []User
	Categories  []Category
	Tags        []Tag
	Series      []Series
	Navigations []Navigation
	Posts       []Post
}

// ErrBlogNotFound는 그 slug의 블로그가 Directus에 없다는 뜻이다.
var ErrBlogNotFound = errors.New("blog not found in directus")

// Content는 slug의 블로그를 읽는다.
func (c *Client) Content(ctx context.Context, slug string) (Content, error) {
	blogs, err := list[Blog](ctx, c, "/items/blogs", "id,slug,name,description,url", url.Values{"filter[slug][_eq]": {slug}})
	if err != nil {
		return Content{}, err
	}
	if len(blogs) != 1 || blogs[0].Slug != slug {
		return Content{}, fmt.Errorf("%w: %q", ErrBlogNotFound, slug)
	}
	content := Content{Blog: blogs[0]}
	filter := url.Values{"filter[blog_id][_eq]": {content.Blog.ID}}

	settings, err := list[Settings](ctx, c, "/items/blog_settings", "allow_ccl,allow_commercial,change_content,license_note", filter)
	if err != nil {
		return Content{}, err
	}
	if len(settings) > 1 {
		return Content{}, fmt.Errorf("directus: blog %q has %d settings", slug, len(settings))
	}
	if len(settings) == 1 {
		content.Settings = &settings[0]
	}
	if content.Categories, err = list[Category](ctx, c, "/items/categories", "id,parent_id,slug,name,icon,sort_order", filter); err != nil {
		return Content{}, err
	}
	if content.Tags, err = list[Tag](ctx, c, "/items/tags", "id,slug,name", filter); err != nil {
		return Content{}, err
	}
	if content.Series, err = list[Series](ctx, c, "/items/series", "id,slug,name,description,thumbnail", filter); err != nil {
		return Content{}, err
	}
	if content.Navigations, err = list[Navigation](ctx, c, "/items/navigations", "id,parent_id,label,url,icon,sort_order", filter); err != nil {
		return Content{}, err
	}
	// deep이 없으면 글 하나의 태그를 서버가 정한 수까지만 준다
	posts := url.Values{
		"filter[blog_id][_eq]": {content.Blog.ID},
		"deep[tags][_limit]":   {"-1"},
	}
	if content.Posts, err = list[Post](ctx, c, "/items/posts",
		"id,author_id,post_idx,slug,title,summary,content,thumbnail,status,visibility,published_at,updated_at,"+
			"categories.categories_id,tags.tags_id,series.series_id", posts); err != nil {
		return Content{}, err
	}
	if content.Users, err = c.users(ctx, content.Posts); err != nil {
		return Content{}, err
	}
	return content, nil
}

// users는 글을 쓴 사람만 읽는다. Directus의 사용자에는 다른 블로그의 사람도 있다.
func (c *Client) users(ctx context.Context, posts []Post) ([]User, error) {
	seen := map[string]bool{}
	var ids []string
	for _, p := range posts {
		if p.AuthorID != nil && !seen[*p.AuthorID] {
			seen[*p.AuthorID] = true
			ids = append(ids, *p.AuthorID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return list[User](ctx, c, "/users", "id,nickname,first_name,last_name,avatar", url.Values{"filter[id][_in]": {strings.Join(ids, ",")}})
}
