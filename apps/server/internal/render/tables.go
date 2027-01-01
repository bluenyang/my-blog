package render

import (
	"bytes"
	"fmt"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// 글 하나의 표 칸을 모두 더한 한도다.
const maxTableCells = 20_000

var tableCellsKey = parser.NewContextKey()

// 파서는 짧은 행을 빈 칸으로 채워서 작은 글도 칸이 (열 수 x 행 수)만큼 늘어난다.
// 표를 만들기 전에 세고, 한도를 넘는 문단은 파서에 넘기지 않는다.
type tableLimit struct{}

func (tableLimit) Transform(p *ast.Paragraph, reader text.Reader, pc parser.Context) {
	lines := p.Lines()
	for i := 1; i < lines.Len(); i++ {
		segment := lines.At(i)
		line := bytes.TrimSpace(segment.Value(reader.Source()))
		if !bytes.ContainsRune(line, '-') || len(bytes.Trim(line, "|:- \t")) > 0 {
			continue
		}
		cells, _ := pc.Get(tableCellsKey).(int)
		cells += (bytes.Count(line, []byte{'|'}) + 1) * (lines.Len() - i)
		pc.Set(tableCellsKey, cells)
		if cells > maxTableCells {
			p.Parent().RemoveChild(p.Parent(), p)
		}
		return
	}
}

func checkTables(pc parser.Context) error {
	if cells, _ := pc.Get(tableCellsKey).(int); cells > maxTableCells {
		return fmt.Errorf("tables have about %d cells, limit is %d", cells, maxTableCells)
	}
	return nil
}
