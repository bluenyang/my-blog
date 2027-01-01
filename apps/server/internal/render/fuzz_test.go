package render_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

func FuzzRender(f *testing.F) {
	files, err := filepath.Glob(filepath.Join("testdata", "golden", "*.in.txt"))
	if err != nil {
		f.Fatal(err)
	}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(source))
	}
	for _, tt := range hostile {
		f.Add(tt.md)
	}
	for _, md := range []string{
		"~~~jungle\n가\n~~~", "~~~jsonata\n\"a\n~~~", "[x[^1]](/a)\n\n[^1]: note",
		"Use the <script> tag here.\n\n## Next", "<a href='/a'><table><a href='/b'>x</a></table></a>",
		"", "\n", "\r\n\r", "\x00", "\xff\xfe", "#", "**", "***a**", "|", "|a\n|-", "```", "~~~[", "> [!", "> [!NOTE]", "::", "::prose-img-grid{",
		"![", "![](", "[^", "[^1]: [^1]", "[^1]\n\n[^1]: # x[^1]", "- - - -", "1)\n\t- x\n\t\t> y", "<", "</", "<!", "&#0;", "&#x110000;", "&nbsp;",
		"a\r\nb\r\n> [!NOTE]\r\n> c\r\n\r\n```go [a.go]\r\nx\r\n```\r\n",
	} {
		f.Add(md)
	}
	r := render.New()
	f.Fuzz(func(t *testing.T, md string) {
		result, problems, err := inspect(r, md)
		if err != nil {
			// HTML 파서는 512겹을 넘는 본문을, 렌더러는 너무 큰 표를 거절한다. 그 밖의 오류는 없어야 한다.
			if !strings.Contains(err.Error(), "exceeds 512 nodes") && !strings.Contains(err.Error(), "cells, limit is") {
				t.Fatalf("render %q: %v", md, err)
			}
			return
		}
		for _, problem := range append(problems, checkTOC(result)...) {
			t.Errorf("%s\nmarkdown: %q\nhtml: %s", problem, md, result.HTML)
		}
	})
}
