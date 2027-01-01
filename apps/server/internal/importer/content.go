package importer

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
	"github.com/bluenyang/my-blog/apps/server/internal/render"
	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// content는 DB에 쓸 수 있게 확인을 마친 내용이다. 서로는 아직 Directus의 식별자로 가리킨다.
type content struct {
	// blog에는 id, 콘텐츠 버전, 다음 글 번호가 없다.
	blog       db.Blog
	users      []directus.User
	categories []directus.Category // 상위가 먼저 나온다
	tags       []directus.Tag      // 가져오는 글이 쓰는 것만
	// unusedTags는 가져오는 글이 쓰지 않는 태그의 식별자다.
	unusedTags  map[string]bool
	series      []directus.Series
	navigations []directus.Navigation // 상위가 먼저 나온다
	posts       []*post
	skipped     []directus.Post
	// maxNumber는 가져오지 않는 글까지 본 가장 큰 번호다. 그 번호를 새 글에 다시 쓰면 안 된다.
	maxNumber int64

	// 아래는 preparer가 채운다. images의 키는 Directus의 파일 식별자, avatars의 키는 사용자 식별자다.
	images  map[string]media.Image
	avatars map[string]string
}

type post struct {
	directus.Post
	category string
	series   string // 시리즈에 없으면 비어 있다
	tags     []string
	rendered render.Result
	// markdown은 이미지 주소를 바꾼 원문이다.
	markdown string
}

var changePolicies = map[string]string{
	"allow":         "allow",
	"share_alike":   "shareAlike",
	"no_derivative": "noDerivative",
}

// validate는 DB에 쓰기 전에 원본의 문제를 모두 찾는다.
func validate(source directus.Content) (*content, []string) {
	v := &validator{content: &content{series: source.Series, unusedTags: map[string]bool{}}}
	v.blog(source)

	v.content.categories = parentsFirst(v, "category", source.Categories,
		func(c directus.Category) (id, parent, name string) { return c.ID, deref(c.ParentID), c.Slug })
	v.content.navigations = parentsFirst(v, "navigation", source.Navigations,
		func(n directus.Navigation) (id, parent, name string) { return n.ID, deref(n.ParentID), n.Label })
	for _, n := range source.Navigations {
		if !validLink(deref(n.URL)) {
			v.problem("navigation %q: url must be relative, http, https or mailto: %q", n.Label, deref(n.URL))
		}
	}

	for _, p := range source.Posts {
		v.content.maxNumber = max(v.content.maxNumber, p.Number)
		if p.Status != "published" || deref(p.Visibility) != "public" {
			v.content.skipped = append(v.content.skipped, p)
			continue
		}
		v.post(source, p)
	}
	slices.SortFunc(v.content.posts, func(a, b *post) int { return cmp.Compare(a.Number, b.Number) })
	slices.SortFunc(v.content.skipped, func(a, b directus.Post) int { return cmp.Compare(a.Number, b.Number) })

	used := map[string]bool{}
	authors := map[string]bool{}
	for _, p := range v.content.posts {
		authors[deref(p.AuthorID)] = true
		for _, id := range p.tags {
			used[id] = true
		}
	}
	for _, t := range source.Tags {
		if used[t.ID] {
			v.content.tags = append(v.content.tags, t)
		} else {
			v.content.unusedTags[t.ID] = true
		}
	}
	for _, u := range source.Users {
		if authors[u.ID] {
			v.content.users = append(v.content.users, u)
		}
	}
	unique(v, "category slug", v.content.categories, func(c directus.Category) string { return c.Slug })
	unique(v, "tag slug", v.content.tags, func(t directus.Tag) string { return t.Slug })
	unique(v, "series slug", v.content.series, func(s directus.Series) string { return s.Slug })
	unique(v, "post number", v.content.posts, func(p *post) string { return fmt.Sprint(p.Number) })
	return v.content, v.problems
}

type validator struct {
	content  *content
	problems []string
}

func (v *validator) problem(format string, args ...any) {
	v.problems = append(v.problems, fmt.Sprintf(format, args...))
}

func (v *validator) blog(source directus.Content) {
	v.content.blog = db.Blog{
		Slug:        source.Blog.Slug,
		Title:       source.Blog.Name,
		Description: deref(source.Blog.Description),
		PublicUrl:   strings.TrimRight(deref(source.Blog.URL), "/"),
		// 설정이 없으면 이용을 허락하지 않은 것이다
		ChangePolicy: "noDerivative",
	}
	if v.content.blog.PublicUrl == "" {
		v.problem("blog %s: no url", source.Blog.Slug)
	}
	s := source.Settings
	if s == nil {
		return
	}
	// 지금 사이트는 값이 비어 있으면 변경을 허용한다고 보여 준다
	policy, ok := changePolicies[cmp.Or(deref(s.ChangeContent), "allow")]
	if !ok {
		v.problem("blog %s: unknown change_content %q", source.Blog.Slug, deref(s.ChangeContent))
	}
	v.content.blog.CclEnabled = s.AllowCCL
	v.content.blog.CommercialUse = s.AllowCommercial
	v.content.blog.ChangePolicy = policy
	v.content.blog.LicenseNote = text(s.LicenseNote)
}

func (v *validator) post(source directus.Content, p directus.Post) {
	out := &post{Post: p}
	before := len(v.problems)
	if p.Number < 1 {
		v.problem("post %d (%s): invalid number", p.Number, p.ID)
	}
	if p.Slug == "" || p.Title == "" {
		v.problem("post %d: no slug or title", p.Number)
	}
	if p.PublishedAt.IsZero() {
		v.problem("post %d: published without published_at", p.Number)
	}
	if out.UpdatedAt.IsZero() {
		out.UpdatedAt = p.PublishedAt
	}
	if !slices.ContainsFunc(source.Users, func(u directus.User) bool { return u.ID == deref(p.AuthorID) }) {
		v.problem("post %d: author is not readable", p.Number)
	}
	if len(p.Categories) != 1 {
		v.problem("post %d: has %d categories, want 1", p.Number, len(p.Categories))
	} else {
		out.category = deref(p.Categories[0].ID)
		if !slices.ContainsFunc(source.Categories, func(c directus.Category) bool { return c.ID == out.category }) {
			v.problem("post %d: category is not in this blog", p.Number)
		}
	}
	switch len(p.Series) {
	case 0:
	case 1:
		out.series = deref(p.Series[0].ID)
		if !slices.ContainsFunc(source.Series, func(s directus.Series) bool { return s.ID == out.series }) {
			v.problem("post %d: series is not in this blog", p.Number)
		}
	default:
		v.problem("post %d: has %d series, want at most 1", p.Number, len(p.Series))
	}
	for _, t := range p.Tags {
		id := deref(t.ID)
		if !slices.ContainsFunc(source.Tags, func(t directus.Tag) bool { return t.ID == id }) {
			v.problem("post %d: a tag is not in this blog", p.Number)
		} else if !slices.Contains(out.tags, id) {
			out.tags = append(out.tags, id)
		}
	}
	if len(v.problems) == before {
		v.content.posts = append(v.content.posts, out)
	}
}

// validLink는 사이드바에 그대로 걸 주소인지 본다. javascript: 같은 것은 누르면 블로그에서 돈다.
func validLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && slices.Contains([]string{"", "http", "https", "mailto"}, u.Scheme)
}

// parentsFirst는 상위를 먼저 만들 수 있게 줄 세운다. 서로를 상위로 가리키거나 상위가 없으면 문제로 적는다.
func parentsFirst[T any](v *validator, kind string, items []T, describe func(T) (id, parent, name string)) []T {
	sorted := make([]T, 0, len(items))
	placed := map[string]bool{"": true}
	rest := items
	for len(rest) > 0 {
		var later []T
		for _, item := range rest {
			id, parent, _ := describe(item)
			if !placed[parent] {
				later = append(later, item)
				continue
			}
			placed[id] = true
			sorted = append(sorted, item)
		}
		if len(later) == len(rest) {
			for _, item := range later {
				_, _, name := describe(item)
				v.problem("%s %q: parent is missing or circular", kind, name)
			}
			break
		}
		rest = later
	}
	return sorted
}

func unique[T any](v *validator, what string, items []T, key func(T) string) {
	seen := map[string]bool{}
	for _, item := range items {
		k := key(item)
		if k == "" {
			v.problem("%s is empty", what)
		} else if seen[k] {
			v.problem("%s %q is used twice", what, k)
		}
		seen[k] = true
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
