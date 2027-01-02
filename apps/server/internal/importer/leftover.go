package importer

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// leftoverSyntax는 마크다운으로 읽혔다면 글자로 남지 않았을 표기다.
var leftoverSyntax = regexp.MustCompile(`\*\*|~~|\[![A-Za-z]+\]|(?m:^::[a-z-]*)|!\[`)

// leftovers는 본문에 그대로 보이는 마크다운 표기를 찾는다. 원문의 오타이거나 렌더러가 모르는 문법이다.
func leftovers(contentHTML string) []string {
	var found []string
	z := html.NewTokenizer(strings.NewReader(contentHTML))
	code := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return found
		case html.StartTagToken:
			if name, _ := z.TagName(); isCode(name) {
				code++
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); isCode(name) {
				code--
			}
		case html.TextToken:
			if code > 0 {
				continue
			}
			for _, match := range leftoverSyntax.FindAllString(string(z.Text()), -1) {
				if !slices.Contains(found, match) {
					found = append(found, match)
				}
			}
		}
	}
}

func isCode(tag []byte) bool { return string(tag) == "pre" || string(tag) == "code" }
