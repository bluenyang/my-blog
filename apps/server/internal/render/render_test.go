package render_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

// 문서를 거의 안 쓰거나 깨진 입력도 오류 없이 지나가야 한다.
func TestSmallInputs(t *testing.T) {
	t.Parallel()
	r := render.New()
	for _, tt := range []struct{ md, want string }{
		{"", ""},
		{"\n\n", ""},
		{"가\r\n나\r\n\r\n다", "<p>가\n나</p>\n<p>다</p>"},
		{"> [!NOTE]\r\n> 가\r\n", "<aside data-callout=\"note\">\n<p>가</p>\n</aside>"},
		{"**", "<p>**</p>"},
		{"a\x00b", "<p>a\uFFFDb</p>"},
		{"[링크", "<p>[링크</p>"},
		{"::", "<p>::</p>"},
		{"![닫지 않음](", "<p>![닫지 않음](</p>"},
	} {
		if got := strings.TrimSpace(mustRender(t, r, tt.md).HTML); got != tt.want {
			t.Errorf("render %q = %q, want %q", tt.md, got, tt.want)
		}
	}
}

// 아주 깊게 겹친 글은 오류로 거절해도 되지만 panic하거나 일부만 돌려주면 안 된다.
func TestDeepNesting(t *testing.T) {
	t.Parallel()
	r := render.New()
	for _, part := range []string{">", "- ", "<u>", "<table><tr><td>", "**a *b ", "[", "![", "::prose-img-grid\n", "> [!NOTE]\n>"} {
		md := strings.Repeat(part, 2000) + "글"
		result, err := r.Render(md, nil)
		if err != nil && (result.HTML != "" || result.TOC != nil) {
			t.Errorf("%q: partial result with error %v", part, err)
		}
		if err == nil {
			mustRender(t, r, md)
		}
	}
}

func TestNilResolver(t *testing.T) {
	t.Parallel()
	result, err := render.New().Render("앞 ![달](a) ![해](b) ![달](a) 뒤", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "<p>앞 달 해 달 뒤</p>"; strings.TrimSpace(result.HTML) != want {
		t.Errorf("html = %s, want %s", result.HTML, want)
	}
	if want := []string{"a", "b", "a"}; !slices.Equal(result.UnresolvedImages, want) {
		t.Errorf("unresolved = %q, want %q", result.UnresolvedImages, want)
	}
}

// resolve는 마크다운 표기를 푼 주소를 받아야 저장된 주소와 비교할 수 있다.
func TestResolverInput(t *testing.T) {
	t.Parallel()
	var got []string
	_, err := render.New().Render(`![](https://example.org/a?x=1&amp;y=2) ![](</가 나.jpg>) ![](a\_b) ![](/%EA%B0%80)`, func(src string) (render.Image, bool) {
		got = append(got, src)
		return render.Image{}, false
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://example.org/a?x=1&y=2", "/가 나.jpg", "a_b", "/%EA%B0%80"}; !slices.Equal(got, want) {
		t.Errorf("resolver got %q, want %q", got, want)
	}
}

// 바꿔 준 주소의 질의 문자열과 조각은 그대로 나와야 한다.
func TestResolvedURL(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"/a.jpg?b=2&a=1", "https://cdn.example.org/a.jpg#x", "//cdn.example.org/a.jpg", "a.jpg"} {
		image := render.Image{URL: src, Srcset: src + " 320w, " + src + " 1.5x", Width: 3, Height: 2}
		result, err := render.New().Render("![](x)", func(string) (render.Image, bool) { return image, true })
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range checkContract(result, images{src: image}) {
			t.Errorf("%s: %s", src, problem)
		}
	}
}

// 하나의 Renderer를 여러 글에 함께 써도 제목 번호나 각주가 섞이지 않아야 한다. -race로 돌린다.
func TestConcurrentRender(t *testing.T) {
	t.Parallel()
	const writers, rounds = 16, 20
	r := render.New()
	document := func(n int) string {
		return fmt.Sprintf("# 제목\n\n## 제목\n\n글 %d[^1] ![그림](image-%d \"설명\")\n\n> [!TIP]\n> 본문\n\n"+
			"```%s [f%d.go]\nvar n = %d\n```\n\n::prose-img-grid\n![](a)\n::\n\n[^1]: 각주 %d\n",
			n, n, []string{"go", "js", "sql", "python"}[n%4], n, n, n)
	}
	want := make([]render.Result, writers)
	for n := range want {
		// 한 번도 쓰지 않은 Renderer로 기준을 만든다.
		want[n] = mustRender(t, render.New(), document(n))
	}
	var wg sync.WaitGroup
	for n := range writers {
		wg.Go(func() {
			for range rounds {
				got, err := r.Render(document(n), images{}.resolve)
				if err != nil {
					t.Errorf("render %d: %v", n, err)
					return
				}
				if !equalResult(got, want[n]) {
					t.Errorf("render %d = %+v, want %+v", n, got, want[n])
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkRender(b *testing.B) {
	r := render.New()
	md := strings.Repeat("## 제목\n\n**값(value)**을 쓰는 글이다.\n\n```go\nvar n = 1\n```\n\n|a|b|\n|-|-|\n|1|2|\n\n", 50)
	b.SetBytes(int64(len(md)))
	for b.Loop() {
		if _, err := r.Render(md, nil); err != nil {
			b.Fatal(err)
		}
	}
}
