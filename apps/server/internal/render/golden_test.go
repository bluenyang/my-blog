package render_test

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

// go test ./internal/render -run TestGolden -update 로 다시 쓴다. 바뀐 HTML은 계약과 비교해 눈으로 확인한다.
var update = flag.Bool("update", false, "rewrite golden files")

// testdata/golden/<이름>.in.txt를 그린 결과를 .out.txt 파일과 비교한다.
// 목차, 2분 이상 읽는 시간, 찾지 못한 이미지가 있으면 .meta.txt에 함께 둔다.
func TestGolden(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("testdata", "golden", "*.in.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no golden cases")
	}
	r := render.New()
	for _, file := range files {
		base := strings.TrimSuffix(file, ".in.txt")
		t.Run(filepath.Base(base), func(t *testing.T) {
			t.Parallel()
			source, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			result := mustRender(t, r, string(source))
			golden(t, base+".out.txt", strings.TrimRight(result.HTML, "\n")+"\n")
			golden(t, base+".meta.txt", metadata(result))
		})
	}
}

// 빈 값은 파일이 없는 것과 같게 본다.
func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if got == "" {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			return
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

func metadata(result render.Result) string {
	var meta strings.Builder
	for _, h := range result.TOC {
		fmt.Fprintf(&meta, "h%d #%s %q\n", h.Level, h.Anchor, h.Title)
	}
	if result.ReadingMinutes > 1 {
		fmt.Fprintf(&meta, "minutes %d\n", result.ReadingMinutes)
	}
	for _, src := range result.UnresolvedImages {
		fmt.Fprintf(&meta, "unresolved %q\n", src)
	}
	return meta.String()
}
