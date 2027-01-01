package render

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// GFM은 물결표 하나도 취소선으로 읽는다. "10~20, 60~80" 같은 범위가 그어지지 않게
// 취소선 파서보다 먼저 물결표 하나를 글자로 가져간다.
type singleTilde struct{}

func (singleTilde) Trigger() []byte { return []byte{'~'} }

func (singleTilde) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, segment := block.PeekLine()
	if block.PrecendingCharacter() == '~' || bytes.HasPrefix(line, []byte("~~")) {
		return nil
	}
	block.Advance(1)
	return ast.NewTextSegment(segment.WithStop(segment.Start + 1))
}
