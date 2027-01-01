package render

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var calloutType = regexp.MustCompile(`^(note|tip|important|warning|caution)$`)

type callouts struct{}

// 첫 줄만 떼어 내고 나머지는 일반 마크다운 문단처럼 파싱한다.
func (callouts) Transform(p *ast.Paragraph, reader text.Reader, _ parser.Context) {
	parent := p.Parent()
	if parent.Kind() != ast.KindBlockquote || parent.FirstChild() != p || p.Lines().Len() == 0 {
		return
	}
	if _, ok := parent.AttributeString("data-callout"); ok {
		return
	}
	first := p.Lines().At(0)
	line := strings.TrimSpace(string(first.Value(reader.Source())))
	if !strings.HasPrefix(line, "[!") || !strings.HasSuffix(line, "]") {
		return
	}
	kind := strings.ToLower(line[2 : len(line)-1])
	if !calloutType.MatchString(kind) {
		return
	}
	parent.SetAttributeString("data-callout", kind)
	if p.Lines().Len() == 1 {
		parent.RemoveChild(parent, p)
	} else {
		p.Lines().SetSliced(1, p.Lines().Len())
	}
}

func renderQuote(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	kind, ok := node.AttributeString("data-callout")
	switch {
	case entering && ok:
		_, _ = fmt.Fprintf(w, "<aside data-callout=\"%s\">\n", kind)
	case ok:
		_, _ = w.WriteString("</aside>\n")
	case entering:
		_, _ = w.WriteString("<blockquote>\n")
	default:
		_, _ = w.WriteString("</blockquote>\n")
	}
	return ast.WalkContinue, nil
}

// 표지만 한 줄씩 파싱하면 닫히지 않은 묶음도 뒤의 블록에 영향을 주지 않는다.
type gridParser struct{}

var (
	kindGridMarker = ast.NewNodeKind("ImageGroupMarker")
	gridStart      = regexp.MustCompile(`^::prose-img-grid(?:\{\s*columns\s*=\s*"([^"]*)"\s*\})?$`)
)

type gridMarker struct {
	ast.BaseBlock
	literal, columns string
	paired           bool
}

func (*gridMarker) Kind() ast.NodeKind              { return kindGridMarker }
func (n *gridMarker) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

func (gridParser) Trigger() []byte                                             { return []byte{':'} }
func (gridParser) CanInterruptParagraph() bool                                 { return true }
func (gridParser) CanAcceptIndentedLine() bool                                 { return false }
func (gridParser) Continue(ast.Node, text.Reader, parser.Context) parser.State { return parser.Close }
func (gridParser) Close(ast.Node, text.Reader, parser.Context)                 {}

func (gridParser) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	marker := &gridMarker{literal: strings.TrimSpace(string(line))}
	if marker.literal != "::" {
		match := gridStart.FindStringSubmatch(marker.literal)
		if match == nil {
			return nil, parser.NoChildren
		}
		marker.columns = match[1]
		if len(marker.columns) != 1 || !strings.Contains("1234", marker.columns) {
			marker.columns = "2"
		}
	}
	marker.SetPos(segment.Start)
	reader.AdvanceToEOL()
	return marker, parser.NoChildren
}

func (n *gridMarker) pair(open map[ast.Node]*gridMarker, source []byte) {
	parent := n.Parent()
	if n.columns != "" {
		open[parent] = n
	} else if start := open[parent]; start != nil {
		start.paired, n.paired = true, true
		delete(open, parent)
		// 빈 줄 없이 이어 쓴 이미지도 묶음의 직접 자식으로 둔다.
		for block := start.NextSibling(); block != n; block = block.NextSibling() {
			if (block.Kind() == ast.KindParagraph || block.Kind() == ast.KindTextBlock) && imagesOnly(block, source) {
				block.SetAttributeString("grouped", true)
			}
		}
	}
}

func renderMarker(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		n := node.(*gridMarker)
		switch {
		case !n.paired:
			_, _ = fmt.Fprintf(w, "<p>%s</p>\n", html.EscapeString(n.literal))
		case n.columns != "":
			_, _ = fmt.Fprintf(w, "<div data-image-group=\"%s\">\n", n.columns)
		default:
			_, _ = w.WriteString("</div>\n")
		}
	}
	return ast.WalkContinue, nil
}
