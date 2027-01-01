// Package render는 저장할 때 본문과 목차를 함께 만든다.
package render

import (
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/microcosm-cc/bluemonday"
	cjkfriendly "github.com/tats-u/goldmark-cjk-friendly/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	ext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Heading은 목차에서 본문의 같은 제목을 가리킨다.
type Heading struct {
	Anchor, Title string
	Level         int
}

// Result는 저장할 본문과 목차를 담는다.
type Result struct {
	HTML string
	TOC  []Heading
}

// Renderer는 글별 상태를 보관하지 않아 여러 고루틴이 함께 쓸 수 있다.
type Renderer struct {
	md     goldmark.Markdown
	policy *bluemonday.Policy
}

// New는 여러 글에 쓸 파서와 HTML 허용 목록을 한 번만 만든다.
func New() *Renderer {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.Linkify, extension.TaskList,
			extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignNone)),
			cjkfriendly.CJKFriendlyEmphasisAndStrikethrough,
		),
		goldmark.WithParserOptions(
			parser.WithParagraphTransformers(util.Prioritized(tableLimit{}, 60)),
		),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(nodes{formatter: codeFormatter()}, 100))),
	)
	return &Renderer{md: md, policy: newPolicy()}
}

type nodes struct{ formatter chroma.Formatter }

func (r nodes) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, r.renderCode)
	reg.Register(ast.KindCodeBlock, r.renderCode)
	reg.Register(ast.KindRawHTML, renderRaw)
	reg.Register(ast.KindHTMLBlock, renderRaw)
}

// Render는 원문을 바꾸지 않는다.
func (r *Renderer) Render(markdown string) (Result, error) {
	// 줄바꿈이 다르면 분석기가 돌려준 토큰과 원문을 비교할 수 없다.
	source := []byte(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(markdown))
	pc := parser.NewContext()
	doc := r.md.Parser().Parse(text.NewReader(source), parser.WithContext(pc))
	if err := checkTables(pc); err != nil {
		return Result{}, err
	}
	if err := stripRawText(doc, source); err != nil {
		return Result{}, fmt.Errorf("strip raw text: %w", err)
	}
	var result Result
	if err := prepare(doc, source); err != nil {
		return Result{}, fmt.Errorf("prepare markdown: %w", err)
	}
	for attempt := range 2 {
		if attempt > 0 {
			dropRaw(doc)
		}
		var buf strings.Builder
		if err := r.md.Renderer().Render(&buf, source, doc); err != nil {
			return Result{}, fmt.Errorf("render markdown: %w", err)
		}
		content, root, err := r.balance(buf.String())
		if err != nil {
			return Result{}, fmt.Errorf("balance content html: %w", err)
		}
		if root != nil {
			result.HTML = content
			result.TOC = tableOfContents(root)
			return result, nil
		}
	}
	return Result{}, fmt.Errorf("unstable content html")
}

func prepare(doc ast.Node, source []byte) error {
	ids := make(anchors)
	var headings []*ast.Heading
	err := ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Heading:
			headings = append(headings, n)
		case *ext.TableCell:
			if n.Alignment != ext.AlignNone {
				n.SetAttributeString("data-align", n.Alignment.String())
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return fmt.Errorf("walk markdown: %w", err)
	}
	for _, h := range headings {
		h.Level = max(2, h.Level)
		title := plainText(h, source)
		id := ids.assign(title)
		h.SetAttributeString("id", id)
	}
	return nil
}
