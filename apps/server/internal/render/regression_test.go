package render_test

import (
	"html"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

func TestLexerFallback(t *testing.T) {
	t.Parallel()
	r := render.New()
	for lang, code := range map[string]string{
		"jungle": "가", "jsonata": "\"a", "ruby": "<% h %>", "crystal": "<% h %>", "caddyfile": "{",
	} {
		md := "~~~" + lang + "\n" + code + "\n~~~"
		want := `<pre data-lang="` + lang + `"><code>` + html.EscapeString(code) + "\n</code></pre>\n"
		if got := mustRender(t, r, md).HTML; got != want {
			t.Errorf("%s: got %q, want %q", lang, got, want)
		}
	}
}

func TestRawTextScope(t *testing.T) {
	t.Parallel()
	r := render.New()
	for _, tag := range []string{"script", "style", "iframe", "title", "textarea", "xmp", "noembed", "noframes", "noscript", "plaintext"} {
		open, close := "<"+tag+">", "</"+strings.ToUpper(tag)+">"
		for md, want := range map[string]string{
			"Use the " + open + " tag & 1 < 2.\n\n## Next":    "<p>Use the  tag &amp; 1 &lt; 2.</p>\n<h2 id=\"next\">Next</h2>",
			"앞" + open + "**비밀** <kbd>x</kbd>" + close + "뒤":  "<p>앞뒤</p>",
			"앞 *가" + open + "나* 다" + close + "뒤":              "<p>앞 <em>가나</em> 다뒤</p>",
			"앞" + open + "글\n\n다음" + close + "뒤":              "<p>앞글</p>\n<p>다음뒤</p>",
			"<div>앞" + open + "1 < 2 & 3" + close + "뒤</div>": "앞뒤",
			"<div>앞" + open + "1 < 2 & 3\n\n## Next":          "앞1 &lt; 2 &amp; 3\n<h2 id=\"next\">Next</h2>",
		} {
			if got := strings.TrimSpace(mustRender(t, r, md).HTML); got != want {
				t.Errorf("render %q = %q, want %q", md, got, want)
			}
		}
	}
}

func TestLinkedReferences(t *testing.T) {
	t.Parallel()
	r := render.New()
	for _, md := range []string{"[x[^1]](/a)", `<a href="/a">x[^1]</a>`} {
		got := mustRender(t, r, md+"\n\n[^1]: note").HTML
		if !strings.Contains(got, `<a href="/a">x</a><sup><a href="#fn-1" id="fnref-1">1</a></sup>`) {
			t.Errorf("reference must follow link: %s", got)
		}
	}
	got := mustRender(t, r, "[**x[^1]**[^1]](/a)\n\n[^1]: note").HTML
	want := `<a href="/a"><strong>x</strong></a><sup><a href="#fn-1" id="fnref-1">1</a></sup><sup><a href="#fn-1" id="fnref-1-2">1</a></sup>`
	if !strings.Contains(got, want) {
		t.Errorf("references out of order: %s", got)
	}
	mustRender(t, r, "before <a href='/a'>x[^1]\n\n[^1]: note")
}

func TestTightImageList(t *testing.T) {
	t.Parallel()
	md := "- ![x](a \"one\")\n- ::prose-img-grid\n  ![x](b \"two\")\n  ![y](c \"three\")\n  ::"
	got := mustRender(t, render.New(), md).HTML
	if !strings.Contains(got, `<div data-image-group="2">`) || strings.Count(got, "<figure>") != 3 {
		t.Fatalf("missing figures: %s", got)
	}
	for _, title := range []string{"one", "two", "three"} {
		if !strings.Contains(got, "<figcaption>"+title+"</figcaption>") {
			t.Errorf("missing %s: %s", title, got)
		}
	}
}

func TestTOCAfterBalance(t *testing.T) {
	t.Parallel()
	md := "<table><tr><td>\n\n## first\n\n</td></tr>\n\n### second\n\n</table>\n\n## a\x00b \\&gt; &#38;gt;"
	got := mustRender(t, render.New(), md)
	if len(got.TOC) != 3 || got.TOC[0].Title != "second" || got.TOC[1].Title != "first" || got.TOC[2].Title != "a\uFFFDb &gt; &gt;" {
		t.Fatalf("toc = %+v, html = %s", got.TOC, got.HTML)
	}
}

func TestImageEscapesOnce(t *testing.T) {
	t.Parallel()
	const label = `\&gt;&#38;lt;&amp;amp;\_&lt;`
	const want = "&gt;&lt;&amp;_<"
	md := "![" + label + "](" + label + " \"" + label + "\")"
	r := render.New()
	got := mustRender(t, r, md)
	root, err := parseFragment(got.HTML)
	if err != nil {
		t.Fatal(err)
	}
	images, captions := find(root, "img"), find(root, "figcaption")
	if len(images) != 1 || len(captions) != 1 || attr(images[0], "alt") != want || textOf(captions[0]) != want {
		t.Errorf("image text: %s", got.HTML)
	}
	result, err := r.Render(md, nil)
	if err != nil || len(result.UnresolvedImages) != 1 || result.UnresolvedImages[0] != want {
		t.Errorf("image source = %q, error = %v", result.UnresolvedImages, err)
	}
}

func TestUnresolvedParagraph(t *testing.T) {
	t.Parallel()
	if got := mustRender(t, render.New(), `![x & y](missing "caption")`).HTML; got != "<p>x &amp; y</p>\n" {
		t.Errorf("unresolved image: %s", got)
	}
}

func TestFosterParenting(t *testing.T) {
	t.Parallel()
	md := `<div><a href="/a"><table><a href="/b">x</a></table></a></div>`
	got := mustRender(t, render.New(), md)
	if !strings.Contains(got.HTML, `<a href="/b">x</a>`) || !strings.Contains(got.HTML, "<table>") {
		t.Errorf("lost content: %s", got.HTML)
	}
}

func TestTableLimit(t *testing.T) {
	t.Parallel()
	r := render.New()
	table := func(n int) string {
		return strings.Repeat("a|", n) + "\n" + strings.Repeat("-|", n) + "\n" + strings.Repeat("x\n", n)
	}
	// 구분선 한 줄은 칸이 아니다. 200열 x (머리글 1행 + 본문 99행)이 정확히 한도다.
	wide := func(rows int) string {
		return "|" + strings.Repeat("a|", 200) + "\n|" + strings.Repeat("-|", 200) + "\n" + strings.Repeat("x\n", rows)
	}
	mustRender(t, r, wide(99))
	for name, md := range map[string]string{
		"one table":         table(5000),
		"over by a row":     wide(100),
		"after a false one": "intro\n|-:-|\n" + table(150),
		"in a quote":        "> " + strings.ReplaceAll(table(300), "\n", "\n> "),
		"many tables":       strings.Repeat(table(100)+"\n\n", 20),
	} {
		result, err := r.Render(md, nil)
		if err == nil || result.HTML != "" {
			t.Errorf("%s: error = %v, html length = %d", name, err, len(result.HTML))
		}
	}
}

func TestRemovedReferences(t *testing.T) {
	t.Parallel()
	r := render.New()
	for _, md := range []string{
		"앞<script>[^a]</script>뒤\n\n[^a]: ## 숨겨진 제목",
		"앞![그림[^a]](missing)뒤\n\n[^a]: ## 숨겨진 제목",
		"앞뒤\n\n[^a]: ## 숨겨진 제목\n\n[^b]: [^a]",
	} {
		got := mustRender(t, r, md)
		if strings.Contains(got.HTML, "숨겨진") || len(got.TOC) != 0 {
			t.Errorf("render %q = %s, toc = %v", md, got.HTML, got.TOC)
		}
	}
	got := mustRender(t, r, "앞<script>[^a]</script>[^b][^b]\n\n[^a]: 가라\n\n[^b]: 나[^c]\n\n[^c]: 다[^b]").HTML
	for _, want := range []string{
		`id="fnref-1">1</a>`, `id="fnref-1-2">1</a>`, `id="fnref-1-3">1</a>`, `id="fnref-2">2</a>`, `<li id="fn-1">`, `<li id="fn-2">`,
	} {
		if strings.Count(got, want) != 1 {
			t.Errorf("want one %s: %s", want, got)
		}
	}
	if strings.Contains(got, "가라") {
		t.Errorf("removed footnote is still there: %s", got)
	}
}

func TestRawTextInAlt(t *testing.T) {
	t.Parallel()
	got := mustRender(t, render.New(), "## ![**a<script>삭제</script>**](missing)\n\n![*b<style>삭제</style>*](x)").HTML
	if strings.Contains(got, "삭제") {
		t.Errorf("removed text is still there: %s", got)
	}
}

func TestCRLFHighlight(t *testing.T) {
	t.Parallel()
	r := render.New()
	const md = "```go\nvar n = 1\n// x\n```\n"
	want := mustRender(t, r, md).HTML
	if !strings.Contains(want, `class="kd"`) {
		t.Fatalf("not highlighted: %s", want)
	}
	for _, eol := range []string{"\r\n", "\r"} {
		if got := mustRender(t, r, strings.ReplaceAll(md, "\n", eol)).HTML; got != want {
			t.Errorf("%q: got %q, want %q", eol, got, want)
		}
	}
}

func TestUnusableImageURL(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"", "#", "#x", "?x", "//", "///a", "http:", "https:///a", "http:a", "data:image/png,x"} {
		result, err := render.New().Render("![그림](a)", func(string) (render.Image, bool) {
			return render.Image{URL: src, Width: 1, Height: 1}, true
		})
		if err != nil || result.HTML != "<p>그림</p>\n" || len(result.UnresolvedImages) != 1 {
			t.Errorf("%q: html = %q, unresolved = %q, error = %v", src, result.HTML, result.UnresolvedImages, err)
		}
	}
}

func TestPartlyResolvedGroup(t *testing.T) {
	t.Parallel()
	got, err := render.New().Render("::prose-img-grid\n![아침](missing)\n![저녁](b)\n::", func(src string) (render.Image, bool) {
		return render.Image{URL: "/b", Width: 1, Height: 1}, src == "b"
	})
	if err != nil || !strings.Contains(got.HTML, "<p>아침</p>") || !strings.Contains(got.HTML, `<img src="/b"`) {
		t.Errorf("html = %s, error = %v", got.HTML, err)
	}
}

func TestSizeLimit(t *testing.T) {
	t.Parallel()
	r := render.New()
	for name, md := range map[string]string{
		"input":  strings.Repeat("a", 256<<10+1),
		"output": strings.Repeat("[x][r] ", 10_000) + "\n\n[r]: /" + strings.Repeat("a", 10_000),
	} {
		result, err := r.Render(md, nil)
		if err == nil || result.HTML != "" {
			t.Errorf("%s: error = %v, html length = %d", name, err, len(result.HTML))
		}
	}
	mustRender(t, r, strings.Repeat("a", 256<<10))
}

func TestTilde(t *testing.T) {
	t.Parallel()
	r := render.New()
	for md, want := range map[string]string{
		"10~20의 값과 60~80의 값":    "<p>10~20의 값과 60~80의 값</p>",
		"~하나~ ~~둘~~은 ~~10~20~~": "<p>~하나~ <del>둘</del>은 <del>10~20</del></p>",
		"앞 ~~~셋~~~ 끝~":          "<p>앞 ~~~셋~~~ 끝~</p>",
		"`a~b~c` \\~x~":         "<p><code>a~b~c</code> ~x~</p>",
	} {
		if got := strings.TrimSpace(mustRender(t, r, md).HTML); got != want {
			t.Errorf("render %q = %q, want %q", md, got, want)
		}
	}
}
