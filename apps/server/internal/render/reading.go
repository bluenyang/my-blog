package render

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// 한글 음절 수/500 + 라틴 문자 단어 수/200을 올림하고 최소 1분으로 잡는다.
// 코드 블록은 절반만 세고, 경계에서 반올림 오차가 없도록 1/2000분 단위로 합산한다.
func readingMinutes(content string) int {
	units, weight := 0, 2
	inWord := false
	z := html.NewTokenizer(strings.NewReader(content))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return max(1, (units+1999)/2000)
		case html.StartTagToken, html.EndTagToken:
			t := z.Token()
			switch t.Data {
			case "pre":
				if t.Type == html.StartTagToken {
					weight = 1
				} else {
					weight = 2
				}
				inWord = false
			case "p", "br", "hr", "li", "td", "th", "tr", "summary", "figcaption":
				inWord = false
			}
		case html.TextToken:
			for _, ch := range string(z.Text()) {
				latin := unicode.Is(unicode.Latin, ch) && unicode.IsLetter(ch)
				switch {
				case ch >= '가' && ch <= '힣':
					units += 2 * weight
				case latin && !inWord:
					units += 5 * weight
				}
				inWord = latin
			}
		}
	}
}
