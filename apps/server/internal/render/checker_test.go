package render_test

import (
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

// 검사기가 아무것도 잡지 못하면 나머지 테스트가 모두 헛돈다.
func TestCheckContractFindsProblems(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"element":             `<script>x</script>`,
		"svg":                 `<svg></svg>`,
		"comment":             `<!-- x -->`,
		"event attribute":     `<p onclick="x">x</p>`,
		"style":               `<p style="color:red">x</p>`,
		"class on p":          `<p class="k">x</p>`,
		"span outside code":   `<p><span class="k">x</span></p>`,
		"wrapper class":       `<pre><code><span class="line">x</span></code></pre>`,
		"unknown class":       `<pre><code><span class="bn-card">x</span></code></pre>`,
		"two classes":         `<pre><code><span class="k s">x</span></code></pre>`,
		"href scheme":         `<a href="javascript:x">x</a>`,
		"href with controls":  "<a href=\" java\tscript:x\">x</a>",
		"href entity":         `<a href="javascript&colon;x">x</a>`,
		"callout kind":        `<aside data-callout="danger">x</aside>`,
		"group columns":       `<div data-image-group="5"></div>`,
		"bare div":            `<div>x</div>`,
		"heading without id":  `<h2>x</h2>`,
		"h1":                  `<h1 id="x">x</h1>`,
		"duplicate id":        `<h2 id="x">x</h2><h2 id="x">x</h2>`,
		"unclosed":            `<p>x`,
		"crossed":             `<p><strong><em>x</strong></em></p>`,
		"implied tbody":       `<table><tr><td>x</td></tr></table>`,
		"block in p":          `<p>x<blockquote>y</blockquote></p>`,
		"foreign image":       `<img src="/x" alt="" width="1" height="1" loading="lazy" decoding="async">`,
		"image without size":  `<img src="/media/a.webp" alt="" loading="lazy" decoding="async">`,
		"figure without text": `<figure></figure>`,
		"lost footnote":       `<p><sup><a href="#fn-1" id="fnref-1">1</a></sup></p>`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if len(checkContract(render.Result{HTML: content, ReadingMinutes: 1}, images{})) == 0 {
				t.Errorf("no problem reported for %s", content)
			}
		})
	}
	if len(checkContract(render.Result{HTML: "<p>x</p>"}, images{})) == 0 {
		t.Error("no problem reported for zero reading minutes")
	}
}

func TestCheckTOCFindsProblems(t *testing.T) {
	t.Parallel()
	const content = `<h2 id="a">A</h2><h3 id="b">B</h3>`
	a, b := render.Heading{Anchor: "a", Title: "A", Level: 2}, render.Heading{Anchor: "b", Title: "B", Level: 3}
	if problems := checkTOC(render.Result{HTML: content, TOC: []render.Heading{a, b}}); len(problems) > 0 {
		t.Errorf("unexpected problems: %v", problems)
	}
	for name, toc := range map[string][]render.Heading{
		"missing": {a},
		"order":   {b, a},
		"level":   {a, {Anchor: "b", Title: "B", Level: 2}},
		"title":   {a, {Anchor: "b", Title: "**B**", Level: 3}},
		"anchor":  {a, {Anchor: "c", Title: "B", Level: 3}},
	} {
		if len(checkTOC(render.Result{HTML: content, TOC: toc})) == 0 {
			t.Errorf("%s: no problem reported", name)
		}
	}
}
