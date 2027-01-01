// Package render는 저장할 때 본문과 목차, 읽는 시간을 함께 만든다.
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

// Image는 레이아웃이 밀리지 않도록 공개 주소와 원본 크기를 함께 담는다.
type Image struct {
	URL, Srcset   string
	Width, Height int
}

// ResolveImage는 본문에 적힌 이미지 주소를 공개 주소와 크기로 바꾼다.
type ResolveImage func(src string) (Image, bool)

// Heading은 목차에서 본문의 같은 제목을 가리킨다.
type Heading struct {
	Anchor, Title string
	Level         int
}

// Result는 저장할 본문과 파생 값, 가져올 때 확인할 이미지 주소를 담는다.
type Result struct {
	HTML             string
	TOC              []Heading
	ReadingMinutes   int
	UnresolvedImages []string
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
			extension.Linkify, extension.TaskList, extension.Footnote,
			extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignNone)),
			cjkfriendly.CJKFriendlyEmphasisAndStrikethrough,
		),
		goldmark.WithParserOptions(
			parser.WithBlockParsers(util.Prioritized(gridParser{}, 800)),
			parser.WithInlineParsers(util.Prioritized(singleTilde{}, 498)),
			parser.WithParagraphTransformers(util.Prioritized(callouts{}, 50), util.Prioritized(tableLimit{}, 60)),
		),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(nodes{formatter: codeFormatter()}, 100))),
	)
	return &Renderer{md: md, policy: newPolicy()}
}

type nodes struct{ formatter chroma.Formatter }

func (r nodes) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindBlockquote, renderQuote)
	reg.Register(kindGridMarker, renderMarker)
	reg.Register(ast.KindImage, renderImage)
	reg.Register(ast.KindParagraph, renderParagraph)
	reg.Register(ast.KindFencedCodeBlock, r.renderCode)
	reg.Register(ast.KindCodeBlock, r.renderCode)
	reg.Register(ast.KindRawHTML, renderRaw)
	reg.Register(ast.KindHTMLBlock, renderRaw)
	reg.Register(ext.KindFootnote, renderFootnote)
	reg.Register(ext.KindFootnoteList, renderFootnote)
	reg.Register(ext.KindFootnoteLink, renderFootnote)
	reg.Register(ext.KindFootnoteBacklink, renderFootnote)
}

// 지금 가장 긴 글은 23KB다. 짧은 입력이 몇 배로 부푸는 문법도 있어 결과도 제한한다.
const (
	maxMarkdown = 256 << 10
	maxHTML     = 16 << 20
)

// limited는 한도를 넘으면 더 쌓지 않는다. 렌더러는 이 오류를 마지막에 돌려준다.
type limited struct{ strings.Builder }

func (w *limited) Write(p []byte) (int, error) {
	if w.Len()+len(p) > maxHTML {
		return 0, fmt.Errorf("content html is over %d bytes", maxHTML)
	}
	return w.Builder.Write(p)
}

// Render는 원문을 바꾸지 않는다. resolve가 nil이면 모든 이미지를 미해결로 남긴다.
func (r *Renderer) Render(markdown string, resolve ResolveImage) (Result, error) {
	if len(markdown) > maxMarkdown {
		return Result{}, fmt.Errorf("markdown is %d bytes, limit is %d", len(markdown), maxMarkdown)
	}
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
	if err := pruneFootnotes(doc); err != nil {
		return Result{}, fmt.Errorf("prune footnotes: %w", err)
	}
	var result Result
	if err := result.prepare(doc, source, resolve); err != nil {
		return Result{}, fmt.Errorf("prepare markdown: %w", err)
	}
	for attempt := range 2 {
		if attempt > 0 {
			dropRaw(doc)
		}
		var buf limited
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
			result.ReadingMinutes = readingMinutes(content)
			return result, nil
		}
	}
	return Result{}, fmt.Errorf("unstable content html")
}

// 각주가 제목보다 뒤에 나와도 같은 id를 쓰지 않도록 먼저 자리를 잡는다.
func (r *Result) prepare(doc ast.Node, source []byte, resolve ResolveImage) error {
	ids := make(anchors)
	var headings []*ast.Heading
	open := make(map[ast.Node]*gridMarker)
	err := ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ext.Footnote:
			ids[footnoteID(n.Index)] = 1
		case *ext.FootnoteLink:
			ids[referenceID(n.Index, n.RefIndex)] = 1
		case *ast.Heading:
			headings = append(headings, n)
		case *gridMarker:
			n.pair(open, source)
		case *ext.TableCell:
			if n.Alignment != ext.AlignNone {
				n.SetAttributeString("data-align", n.Alignment.String())
			}
		case *ast.Image:
			r.resolveImage(n, resolve)
			return ast.WalkSkipChildren, nil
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
