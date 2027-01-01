package render

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/yuin/goldmark/ast"
	ext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func footnoteID(index int) string { return "fn-" + strconv.Itoa(index) }

// 같은 각주를 여러 번 가리켜도 원래 읽던 위치로 돌아올 수 있게 한다.
func referenceID(index, ref int) string {
	id := "fnref-" + strconv.Itoa(index)
	if ref > 0 {
		id += "-" + strconv.Itoa(ref+1)
	}
	return id
}

// 파서는 나중에 지워질 참조와 이미지 대체 글 안의 참조도 센다.
// 본문에서 실제로 닿는 각주만 남기고 번호와 돌아가는 링크를 다시 만든다.
func pruneFootnotes(doc ast.Node) error {
	list, ok := doc.LastChild().(*ext.FootnoteList)
	if !ok {
		return nil
	}
	notes := make(map[int]*ext.Footnote)
	for n := list.FirstChild(); n != nil; n = n.NextSibling() {
		note := n.(*ext.Footnote)
		notes[note.Index] = note
	}
	doc.RemoveChild(doc, list)
	list.RemoveChildren(list)

	var kept []*ext.Footnote
	refs := make(map[*ext.Footnote][]*ext.FootnoteLink)
	collect := func(root ast.Node) error {
		return ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if node.Kind() == ast.KindImage {
				return ast.WalkSkipChildren, nil
			}
			if link, ok := node.(*ext.FootnoteLink); ok && entering {
				note := notes[link.Index]
				if refs[note] == nil {
					kept = append(kept, note)
				}
				refs[note] = append(refs[note], link)
			}
			return ast.WalkContinue, nil
		})
	}
	if err := collect(doc); err != nil {
		return err
	}
	// 각주 안에서 다른 각주를 가리킬 수 있어 도는 동안 kept가 늘어난다.
	for i := 0; i < len(kept); i++ {
		if err := collect(kept[i]); err != nil {
			return err
		}
	}
	for i, note := range kept {
		note.Index = i + 1
		var end ast.Node = note
		if last := note.LastChild(); last != nil && ast.IsParagraph(last) {
			end = last
		}
		for last := end.LastChild(); last != nil && last.Kind() == ext.KindFootnoteBacklink; last = end.LastChild() {
			end.RemoveChild(end, last)
		}
		for ref, link := range refs[note] {
			link.Index, link.RefIndex = note.Index, ref
			back := ext.NewFootnoteBacklink(note.Index)
			back.RefIndex = ref
			end.AppendChild(end, back)
		}
		list.AppendChild(list, note)
	}
	if len(kept) > 0 {
		doc.AppendChild(doc, list)
	}
	return nil
}

func renderFootnote(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	switch n := node.(type) {
	case *ext.FootnoteList:
		if entering {
			_, _ = w.WriteString("<section data-footnotes>\n<ol>\n")
		} else {
			_, _ = w.WriteString("</ol>\n</section>\n")
		}
	case *ext.Footnote:
		if entering {
			_, _ = fmt.Fprintf(w, `<li id="%s">`, footnoteID(n.Index))
		} else {
			_, _ = w.WriteString("</li>\n")
		}
	case *ext.FootnoteLink:
		if entering {
			_, _ = fmt.Fprintf(w, `<sup href="#%s" id="%s">%d</sup>`, footnoteID(n.Index), referenceID(n.Index, n.RefIndex), n.Index)
		}
	case *ext.FootnoteBacklink:
		if entering {
			_, _ = fmt.Fprintf(w, ` <a href="#%s">↩</a>`, referenceID(n.Index, n.RefIndex))
		}
	}
	return ast.WalkContinue, nil
}

// 마크다운 링크와 직접 쓴 링크를 모두 확인할 수 있을 때까지 a 생성을 미룬다.
// 직접 쓴 sup에는 속성을 허용하지 않아 렌더러가 만든 참조만 골라낼 수 있다.
func linkReferences(body *html.Node) {
	var refs []*html.Node
	for n := range body.Descendants() {
		if n.DataAtom == atom.Sup && attribute(n, "id") != "" {
			refs = append(refs, n)
		}
	}
	// 뒤에서부터 옮기면 한 링크에 있는 여러 각주의 순서도 유지된다.
	for _, ref := range slices.Backward(refs) {
		var link *html.Node
		for p := ref.Parent; p != nil; p = p.Parent {
			if p.DataAtom == atom.A {
				link = p
			}
		}
		if link != nil {
			ref.Parent.RemoveChild(ref)
			link.Parent.InsertBefore(ref, link.NextSibling)
		}
		a := &html.Node{Type: html.ElementNode, Data: "a", DataAtom: atom.A, Attr: ref.Attr}
		ref.Attr = nil
		for ref.FirstChild != nil {
			child := ref.FirstChild
			ref.RemoveChild(child)
			a.AppendChild(child)
		}
		ref.AppendChild(a)
	}
}
