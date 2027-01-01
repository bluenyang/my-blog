package render

import (
	"bytes"
	"regexp"
	"slices"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
	"golang.org/x/net/html"
)

func rawText(tag string) bool {
	switch tag {
	case "script", "style", "iframe", "title", "textarea", "xmp", "noembed", "noframes", "noscript", "plaintext":
		return true
	}
	return false
}

// 이미지의 대체 글까지 모두 본다. 남은 내용으로 각주와 제목을 정해야 하므로 먼저 부른다.
func stripRawText(doc ast.Node, source []byte) error {
	return ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			stripInlineRawText(node, source)
		}
		return ast.WalkContinue, nil
	})
}

// 같은 부모 아래에 닫는 태그가 있을 때만 사이의 마크다운까지 지운다.
// 닫히지 않은 태그를 중간 HTML에 쓰면 HTML 파서가 뒤의 문단까지 삼킨다.
func stripInlineRawText(parent ast.Node, source []byte) {
	ends := make(map[string]ast.Node)
	pairs := make(map[ast.Node]ast.Node)
	for n := parent.LastChild(); n != nil; n = n.PreviousSibling() {
		raw, ok := n.(*ast.RawHTML)
		if !ok {
			continue
		}
		z := html.NewTokenizer(bytes.NewReader(raw.Segments.Value(source)))
		typ := z.Next()
		name, _ := z.TagName()
		tag := string(name)
		if !rawText(tag) {
			continue
		}
		switch typ {
		case html.EndTagToken:
			ends[tag] = n
		case html.StartTagToken, html.SelfClosingTagToken:
			if end := ends[tag]; end != nil {
				pairs[n] = end
			}
		}
	}
	if len(pairs) == 0 {
		return
	}
	for n := parent.FirstChild(); n != nil; {
		if end := pairs[n]; end != nil {
			for n != end {
				next := n.NextSibling()
				parent.RemoveChild(parent, n)
				n = next
			}
		}
		n = n.NextSibling()
	}
}

// HTML 표준에서 plaintext는 문서 끝까지 읽지만 본문에서는 명시한 닫기 태그를 존중한다.
var plaintextEnd = regexp.MustCompile(`(?i)</plaintext\s*>`)

func renderRaw(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	var raw []byte
	switch n := node.(type) {
	case *ast.RawHTML:
		raw = n.Segments.Value(source)
	case *ast.HTMLBlock:
		raw = n.Lines().Value(source)
		if n.HasClosure() {
			raw = append(raw, n.ClosureLine.Value(source)...)
		}
	}
	z := html.NewTokenizer(bytes.NewReader(raw))
	for z.Next() != html.ErrorToken {
		raw = raw[len(z.Raw()):]
		t := z.Token()
		switch t.Type {
		case html.TextToken:
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			if rawText(t.Data) && t.Type != html.EndTagToken {
				if t.Data == "plaintext" {
					if end := plaintextEnd.FindIndex(raw); end != nil {
						raw = raw[end[1]:]
						z = html.NewTokenizer(bytes.NewReader(raw))
						continue
					}
				}
				// 토크나이저는 해당 요소의 본문을 텍스트 토큰 하나로 읽는다.
				if z.Next() == html.TextToken {
					raw = raw[len(z.Raw()):]
					content := z.Token()
					if z.Next() != html.EndTagToken {
						_, _ = w.WriteString(content.String())
						return ast.WalkContinue, nil
					}
				}
				raw = raw[len(z.Raw()):]
				continue
			}
			if !slices.Contains(rawTags, t.Data) {
				continue
			}
			t.Attr = slices.DeleteFunc(t.Attr, func(a html.Attribute) bool {
				switch t.Data {
				case "a":
					return a.Key != "href"
				case "th", "td":
					return a.Key != "colspan" && a.Key != "rowspan"
				default:
					return true
				}
			})
		default:
			continue
		}
		_, _ = w.WriteString(t.String())
	}
	return ast.WalkContinue, nil
}

// 재시도할 때는 이미지 주소를 다시 조회하지 않고 직접 쓴 HTML만 뺀다.
func dropRaw(doc ast.Node) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			for child := n.FirstChild(); child != nil; {
				next := child.NextSibling()
				switch child.(type) {
				case *ast.RawHTML, *ast.HTMLBlock:
					n.RemoveChild(n, child)
				}
				child = next
			}
		}
		return ast.WalkContinue, nil
	})
}
