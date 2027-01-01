package render_test

import (
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

// 한글 500음절과 라틴 단어 200개가 각각 1분이고, 코드 블록은 절반이며, 합계를 올린다.
func TestReadingMinutes(t *testing.T) {
	t.Parallel()
	hangul := func(n int) string { return strings.Repeat("가", n) }
	words := func(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }
	code := func(body string) string { return "```\n" + body + "\n```" }
	r := render.New()
	for _, tt := range []struct {
		name, md string
		want     int
	}{
		{"empty", "", 1},
		{"blank", " \n\n", 1},
		{"one syllable", "가", 1},
		{"hangul 500", hangul(500), 1},
		{"hangul 501", hangul(501), 2},
		{"hangul 1000", hangul(1000), 2},
		{"hangul 1001", hangul(1001), 3},
		{"words 200", words(200), 1},
		{"words 201", words(201), 2},
		{"words 400", words(400), 2},
		{"mixed exactly one", hangul(250) + " " + words(100), 1},
		{"mixed one more syllable", hangul(251) + " " + words(100), 2},
		{"mixed one more word", hangul(250) + " " + words(101), 2},
		{"code hangul 1000", code(hangul(1000)), 1},
		{"code hangul 1001", code(hangul(1001)), 2},
		{"code words 400", code(words(400)), 1},
		{"code words 401", code(words(401)), 2},
		{"indented code", "    " + hangul(1000), 1},
		{"text and code exactly two", hangul(500) + "\n\n" + code(hangul(1000)), 2},
		{"text and code over two", hangul(500) + "\n\n" + code(hangul(1001)), 3},
		{"text after code is full weight", code("x") + "\n\n" + hangul(500), 2},
		{"inline code is full weight", "`" + hangul(501) + "`", 2},
		{"highlighted word counts once", "```go\n" + strings.Repeat("word\n", 400) + "```", 1},
		{"split word counts once", strings.TrimSpace(strings.Repeat("w**or**d ", 200)), 1},
		{"heading counts", "## " + hangul(501), 2},
		{"markup does not count", "[가](https://example.org/" + words(1) + strings.Repeat("/word", 300) + ")", 1},
		{"digits and symbols do not count", strings.Repeat("123 !? ", 1000), 1},
		{"dropped html does not count", "<script>" + words(300) + "</script>", 1},
		{"table cells are separate words", "|a|b|\n|-|-|\n" + strings.Repeat("|a|b|\n", 100), 2},
		{"lines are separate words", strings.Repeat("word\n", 201), 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := mustRender(t, r, tt.md).ReadingMinutes; got != tt.want {
				t.Errorf("reading minutes = %d, want %d", got, tt.want)
			}
		})
	}
}
