package render

import (
	"regexp"

	"github.com/microcosm-cc/bluemonday"
)

var rawTags = []string{"table", "thead", "tbody", "tr", "th", "td", "sub", "sup", "ins", "del", "u", "a", "code", "hr", "br", "kbd", "mark", "details", "summary"}

// 모든 변환을 끝낸 뒤 한 정책으로 태그와 속성 값을 검사한다.
func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements(rawTags...)
	p.AllowElements("p", "strong", "em", "blockquote", "ol", "ul", "li", "pre")
	p.AllowRelativeURLs(true).AllowURLSchemes("http", "https", "mailto")
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^[\p{L}\p{Nd}]+(-[\p{L}\p{Nd}]+)*$`)).OnElements("h2", "h3", "h4", "h5", "h6")
	empty := regexp.MustCompile(`^$`)
	p.AllowAttrs("checked", "disabled").Matching(empty).OnElements("input")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("start").Matching(regexp.MustCompile(`^\d+$`)).OnElements("ol")
	p.AllowAttrs("data-align").Matching(regexp.MustCompile(`^(left|center|right)$`)).OnElements("th", "td")
	positive := regexp.MustCompile(`^[1-9]\d*$`)
	p.AllowAttrs("colspan", "rowspan").Matching(positive).OnElements("th", "td")
	return p
}
