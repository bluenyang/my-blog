package render

import (
	"regexp"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/microcosm-cc/bluemonday"
)

var rawTags = []string{"table", "thead", "tbody", "tr", "th", "td", "sub", "sup", "ins", "del", "u", "a", "code", "hr", "br", "kbd", "mark", "details", "summary"}

// 모든 변환을 끝낸 뒤 한 정책으로 태그와 속성 값을 검사한다.
func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements(rawTags...)
	p.AllowElements("p", "strong", "em", "blockquote", "ol", "ul", "li", "pre", "figure", "figcaption")
	p.AllowRelativeURLs(true).AllowURLSchemes("http", "https", "mailto")
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^[\p{L}\p{Nd}]+(-[\p{L}\p{Nd}]+)*$`)).OnElements("h2", "h3", "h4", "h5", "h6")
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^fnref-[1-9]\d*(-[1-9]\d*)?$`)).OnElements("a")
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^fn-[1-9]\d*$`)).OnElements("li")
	empty := regexp.MustCompile(`^$`)
	p.AllowAttrs("data-footnotes").Matching(empty).OnElements("section")
	p.AllowAttrs("checked", "disabled").Matching(empty).OnElements("input")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("start").Matching(regexp.MustCompile(`^\d+$`)).OnElements("ol")
	p.AllowAttrs("data-callout").Matching(calloutType).OnElements("aside")
	p.AllowAttrs("data-image-group").Matching(regexp.MustCompile(`^[1-4]$`)).OnElements("div")
	p.AllowAttrs("data-align").Matching(regexp.MustCompile(`^(left|center|right)$`)).OnElements("th", "td")
	positive := regexp.MustCompile(`^[1-9]\d*$`)
	p.AllowAttrs("colspan", "rowspan").Matching(positive).OnElements("th", "td")
	p.AllowAttrs("width", "height").Matching(positive).OnElements("img")
	p.AllowAttrs("src", "alt", "srcset").OnElements("img")
	p.AllowAttrs("loading").Matching(regexp.MustCompile(`^lazy$`)).OnElements("img")
	p.AllowAttrs("decoding").Matching(regexp.MustCompile(`^async$`)).OnElements("img")
	p.AllowAttrs("data-lang").Matching(language).OnElements("pre")
	p.AllowAttrs("data-filename").Matching(filename).OnElements("pre")
	p.AllowAttrs("class").Matching(tokenClasses()).OnElements("span")
	return p
}

func tokenClasses() *regexp.Regexp {
	var classes []string
	for token, name := range chroma.StandardTypes {
		if name != "" && (token > 0 || token == chroma.Error || token == chroma.Other) {
			classes = append(classes, regexp.QuoteMeta(name))
		}
	}
	slices.Sort(classes)
	return regexp.MustCompile("^(" + strings.Join(classes, "|") + ")$")
}
