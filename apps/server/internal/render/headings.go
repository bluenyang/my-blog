package render

import (
	"bufio"
	"bytes"
	stdhtml "html"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
)

// anchors는 각 이름에 마지막으로 붙인 번호를 기억한다.
type anchors map[string]int

func (ids anchors) assign(title string) string {
	var slug strings.Builder
	space := false
	for _, ch := range title {
		switch {
		case unicode.IsSpace(ch):
			space = slug.Len() > 0
		case unicode.IsLetter(ch) || unicode.IsDigit(ch):
			if space {
				slug.WriteByte('-')
				space = false
			}
			slug.WriteRune(unicode.ToLower(ch))
		}
	}
	base := slug.String()
	if base == "" {
		base = "section"
	}
	id := base
	for ids[id] > 0 {
		ids[base]++
		id = base + "-" + strconv.Itoa(ids[base])
	}
	ids[id] = 1
	return id
}

func unescape(b []byte) string {
	if !bytes.ContainsAny(b, "\\&\x00") {
		return string(b)
	}
	// 본문과 같은 한 번의 스캔으로 역슬래시와 문자 참조를 처리한다.
	var escaped strings.Builder
	w := bufio.NewWriter(&escaped)
	gmhtml.DefaultWriter.Write(w, b)
	_ = w.Flush()
	return stdhtml.UnescapeString(escaped.String())
}

// 제목 앵커와 대체 글에는 링크 주소나 강조 표시를 넣지 않는다.
func plainText(node ast.Node, source []byte) string {
	var s strings.Builder
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.RawHTML:
			z := html.NewTokenizer(bytes.NewReader(v.Segments.Value(source)))
			if typ := z.Next(); typ == html.StartTagToken || typ == html.SelfClosingTagToken {
				if tag := z.Token().Data; tag == "br" || tag == "hr" {
					s.WriteByte(' ')
				}
			}
		case *ast.Text:
			if v.IsRaw() || v.Parent().Kind() == ast.KindCodeSpan {
				s.Write(v.Value(source))
			} else {
				s.WriteString(unescape(v.Value(source)))
			}
			if v.SoftLineBreak() || v.HardLineBreak() {
				s.WriteByte(' ')
			}
		case *ast.String:
			s.Write(v.Value)
		case *ast.AutoLink:
			s.Write(v.Label(source))
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(s.String()), " ")
}

// 표 안팎으로 이동한 제목도 최종 HTML의 순서와 글자를 따른다.
func tableOfContents(root *html.Node) []Heading {
	var toc []Heading
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h2", "h3", "h4", "h5", "h6":
			if id := attribute(n, "id"); id != "" {
				var title strings.Builder
				writeHeadingText(&title, n)
				toc = append(toc, Heading{Anchor: id, Level: int(n.Data[1] - '0'), Title: strings.Join(strings.Fields(title.String()), " ")})
			}
		}
	}
	return toc
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func writeHeadingText(title *strings.Builder, n *html.Node) {
	if n.Type == html.TextNode {
		title.WriteString(n.Data)
		return
	}
	switch n.Data {
	case "img":
		title.WriteString(attribute(n, "alt"))
	case "br", "hr":
		title.WriteByte(' ')
	case "a":
		if strings.HasPrefix(attribute(n, "id"), "fnref-") {
			return
		}
	}
	for child := range n.ChildNodes() {
		writeHeadingText(title, child)
	}
}
