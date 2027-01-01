// Package content는 한 시점의 공개 콘텐츠를 사이트 빌드용으로 묶는다.
package content

import (
	"errors"
	"time"
)

var ErrBlogNotFound = errors.New("blog not found")

type SiteSnapshot struct {
	Outcome        string            `json:"outcome"`
	BlogInfo       PublicBlog        `json:"blogInfo"`
	PostCount      int               `json:"postCount"`
	Categories     []*PublicCategory `json:"categories"`
	Tags           []*PublicTag      `json:"tags"`
	SeriesList     []*PublicSeries   `json:"seriesList"`
	Navigation     []*PublicLink     `json:"navigation"`
	GoneNumbers    []int64           `json:"goneNumbers"`
	ContentVersion int64             `json:"contentVersion"`
	Posts          []PostDetail      `json:"posts"`
}

type PublicBlog struct {
	Slug        string         `json:"slug"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	PublicURL   string         `json:"publicUrl"`
	License     *PublicLicense `json:"license,omitempty"`
}

type PublicLicense struct {
	Code          string `json:"code"`
	URL           string `json:"url"`
	CommercialUse bool   `json:"commercialUse"`
	ChangePolicy  string `json:"changePolicy"`
	Note          string `json:"note,omitempty"`
}

type PublicImage struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Alt    string `json:"alt"`
	Srcset string `json:"srcset"`
}

type PublicCategory struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Icon       string `json:"icon,omitempty"`
	ParentSlug string `json:"parentSlug,omitempty"`
	PostCount  int    `json:"postCount"`
}

type PublicTag struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	PostCount int    `json:"postCount"`
}

type PublicSeries struct {
	Slug        string       `json:"slug"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Icon        string       `json:"icon,omitempty"`
	PostCount   int          `json:"postCount"`
	Cover       *PublicImage `json:"cover,omitempty"`
}

type PublicLink struct {
	Label    string        `json:"label"`
	URL      string        `json:"url,omitempty"`
	Icon     string        `json:"icon,omitempty"`
	Children []*PublicLink `json:"children"`
}

type PublicAuthor struct {
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type PostSummary struct {
	Number         int64           `json:"number"`
	Slug           string          `json:"slug"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary,omitempty"`
	PublishedAt    time.Time       `json:"publishedAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	ReadingMinutes int32           `json:"readingMinutes"`
	Author         PublicAuthor    `json:"author"`
	Category       *PublicCategory `json:"category"`
	Series         *PublicSeries   `json:"series,omitempty"`
	SeriesPosition int32           `json:"seriesPosition,omitempty"`
	Tags           []*PublicTag    `json:"tags"`
	Cover          *PublicImage    `json:"cover,omitempty"`
}

type PostDetail struct {
	PostSummary
	ContentHTML string         `json:"contentHtml"`
	ContentMD   string         `json:"contentMd"`
	TOC         []TocEntry     `json:"toc"`
	SeriesPosts []*PostSummary `json:"seriesPosts"`
	Previous    *PostSummary   `json:"previous,omitempty"`
	Next        *PostSummary   `json:"next,omitempty"`
}

type TocEntry struct {
	Anchor string `json:"anchor"`
	Title  string `json:"title"`
	Level  int    `json:"level"`
}
