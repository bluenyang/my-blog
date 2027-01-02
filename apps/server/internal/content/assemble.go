package content

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/bluenyang/my-blog/apps/server/internal/media"
	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

type snapshotRows struct {
	blog       db.Blog
	categories []db.Category
	tags       []db.Tag
	series     []db.Series
	navigation []db.Navigation
	covers     []db.Medium
	posts      []db.Post
	authors    map[int64]db.User
	postTags   map[int64][]int64
	gone       []int64
}

func (r *snapshotRows) assemble(base string) (*SiteSnapshot, error) {
	covers, err := publicCovers(r.covers, base)
	if err != nil {
		return nil, err
	}
	s := &SiteSnapshot{
		Outcome: "ok", ContentVersion: r.blog.ContentVersion,
		BlogInfo: PublicBlog{
			Slug: r.blog.Slug, Title: r.blog.Title, Description: r.blog.Description, PublicURL: r.blog.PublicUrl,
			License: license(r.blog),
		},
		PostCount: len(r.posts), Posts: make([]PostDetail, len(r.posts)),
		Navigation: navigation(r.navigation), GoneNumbers: r.gone,
		Categories: make([]*PublicCategory, 0, len(r.categories)),
		Tags:       make([]*PublicTag, 0, len(r.tags)),
		SeriesList: make([]*PublicSeries, 0, len(r.series)),
	}
	if s.GoneNumbers == nil {
		s.GoneNumbers = []int64{}
	}

	// 목록과 글이 같은 분류를 가리켜야 집계가 끝난 뒤에도 수가 맞는다.
	categories := make(map[int64]*PublicCategory, len(r.categories))
	parents := make(map[int64]int64)
	for _, row := range r.categories {
		c := &PublicCategory{Slug: row.Slug, Name: row.Name, Icon: row.Icon.String}
		categories[row.ID] = c
		s.Categories = append(s.Categories, c)
		if row.ParentID.Valid {
			parents[row.ID] = row.ParentID.Int64
		}
	}
	for id, parent := range parents {
		categories[id].ParentSlug = categories[parent].Slug
	}
	tags := make(map[int64]*PublicTag, len(r.tags))
	for _, row := range r.tags {
		t := &PublicTag{Slug: row.Slug, Name: row.Name}
		tags[row.ID] = t
		s.Tags = append(s.Tags, t)
	}
	series := make(map[int64]*PublicSeries, len(r.series))
	for _, row := range r.series {
		item := &PublicSeries{
			Slug: row.Slug, Name: row.Name, Description: row.Description,
			Icon: row.Icon.String, Cover: covers[row.CoverMediaID.Int64],
		}
		series[row.ID] = item
		s.SeriesList = append(s.SeriesList, item)
	}

	for i, row := range r.posts {
		author := r.authors[row.AuthorID]
		p := &s.Posts[i]
		p.PostSummary = PostSummary{
			Number: row.Number, Slug: row.Slug, Title: row.Title, Summary: row.Summary.String,
			PublishedAt: row.PublishedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
			ReadingMinutes: row.ReadingMinutes, Author: PublicAuthor{Nickname: author.Nickname},
			Category: categories[row.CategoryID],
			Series:   series[row.SeriesID.Int64], SeriesPosition: row.SeriesPosition.Int32,
			Cover: covers[row.CoverMediaID.Int64], Tags: make([]*PublicTag, 0, len(r.postTags[row.ID])),
		}
		if author.AvatarKey.Valid {
			p.Author.AvatarURL = media.Image{Key: author.AvatarKey.String}.OriginalURL(base)
		}
		countCategory(categories, parents, row.CategoryID)
		for _, id := range r.postTags[row.ID] {
			tags[id].PostCount++
			p.Tags = append(p.Tags, tags[id])
		}
		p.ContentHTML, p.ContentMD = row.ContentHtml, row.ContentMd
		if err := json.Unmarshal(row.Toc, &p.TOC); err != nil {
			return nil, fmt.Errorf("decode toc of post %d: %w", row.Number, err)
		}
	}
	linkPosts(s.Posts)
	return s, nil
}

func countCategory(categories map[int64]*PublicCategory, parents map[int64]int64, id int64) {
	// 순환이 있어도 글 하나는 각 카테고리에 한 번만 센다.
	seen := map[int64]bool{}
	for categories[id] != nil && !seen[id] {
		seen[id] = true
		categories[id].PostCount++
		id = parents[id]
	}
}

func linkPosts(posts []PostDetail) {
	groups := map[*PublicSeries][]*PostSummary{}
	for i := range posts {
		p := &posts[i]
		if i > 0 {
			p.Next = &posts[i-1].PostSummary
			posts[i-1].Previous = &p.PostSummary
		}
		p.SeriesPosts = []*PostSummary{}
		if p.Series != nil {
			groups[p.Series] = append(groups[p.Series], &p.PostSummary)
		}
	}
	for series, group := range groups {
		series.PostCount = len(group)
		slices.SortFunc(group, func(a, b *PostSummary) int { return cmp.Compare(a.SeriesPosition, b.SeriesPosition) })
	}
	for i := range posts {
		if series := posts[i].Series; series != nil {
			posts[i].SeriesPosts = groups[series]
		}
	}
}

func navigation(rows []db.Navigation) []*PublicLink {
	roots := []*PublicLink{}
	links := make(map[int64]*PublicLink, len(rows))
	for _, r := range rows {
		links[r.ID] = &PublicLink{Label: r.Label, URL: r.Url.String, Icon: r.Icon.String, Children: []*PublicLink{}}
	}
	// 부모가 하나라 순환하는 묶음은 최상위 메뉴에서 닿지 않는다.
	for _, r := range rows {
		if !r.ParentID.Valid {
			roots = append(roots, links[r.ID])
		} else {
			parent := links[r.ParentID.Int64]
			parent.Children = append(parent.Children, links[r.ID])
		}
	}
	return roots
}

func license(b db.Blog) *PublicLicense {
	if !b.CclEnabled {
		return nil
	}
	code := "BY"
	if !b.CommercialUse {
		code += "-NC"
	}
	switch b.ChangePolicy {
	case "shareAlike":
		code += "-SA"
	case "noDerivative":
		code += "-ND"
	}
	return &PublicLicense{
		Code: "CC " + code + " 4.0", URL: "https://creativecommons.org/licenses/" + strings.ToLower(code) + "/4.0/",
		CommercialUse: b.CommercialUse, ChangePolicy: b.ChangePolicy, Note: b.LicenseNote.String,
	}
}

func publicCovers(rows []db.Medium, base string) (map[int64]*PublicImage, error) {
	covers := make(map[int64]*PublicImage, len(rows))
	for _, r := range rows {
		image := media.Image{Key: r.Key}
		if err := json.Unmarshal(r.Variants, &image.Variants); err != nil {
			return nil, fmt.Errorf("decode variants of cover %d: %w", r.ID, err)
		}
		width, height := int(r.Width), int(r.Height)
		if n := len(image.Variants); n > 0 {
			largest := image.Variants[n-1]
			width, height = largest.Width, largest.Height
		} else if r.Mime != "image/svg+xml" && r.Mime != "image/gif" {
			return nil, fmt.Errorf("cover %d has no variants", r.ID)
		}
		url, srcset := image.URLs(base)
		covers[r.ID] = &PublicImage{URL: url, Width: width, Height: height, Alt: r.Alt, Srcset: srcset}
	}
	return covers, nil
}
