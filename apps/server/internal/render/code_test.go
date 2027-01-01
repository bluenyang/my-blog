package render_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

// 강조하다가 코드의 글자가 빠지거나 바뀌면 안 된다. Chroma가 아는 언어를 모두 돌린다.
func TestHighlightKeepsCode(t *testing.T) {
	t.Parallel()
	const code = "#!/bin/sh\n<?php $a = \"b\\n\"; // 주석 & <b>\n{{ .X }} 'c' `d` [1, 2.5e3] @e #{f} %g\n\tif (a < b && c > d) { return; }\n\n/* 끝 */ --- = := <% h %> \"닫지 않음\n"
	r := render.New()
	for _, name := range lexers.Names(true) {
		lang := strings.ToLower(name)
		if strings.ContainsFunc(lang, func(ch rune) bool { return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789+#.-", ch) }) {
			continue
		}
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			result := mustRender(t, r, "```"+lang+"\n"+code+"```\n")
			root, err := parseFragment(result.HTML)
			if err != nil {
				t.Fatal(err)
			}
			blocks := find(root, "pre")
			if len(blocks) != 1 || attr(blocks[0], "data-lang") != lang {
				t.Fatalf("unexpected blocks in %s", result.HTML)
			}
			if got := textOf(blocks[0]); got != code {
				t.Errorf("code = %q, want %q", got, code)
			}
		})
	}
}

func TestAliases(t *testing.T) {
	t.Parallel()
	r := render.New()
	const code = "SELECT '<p class=\"a\">' FROM t WHERE n = 1;\n"
	block := func(lang string) string {
		t.Helper()
		html := mustRender(t, r, "```"+lang+"\n"+code+"```").HTML
		_, after, found := strings.Cut(html, ">")
		if !found || !strings.HasPrefix(html, `<pre data-lang="`+lang+`"`) {
			t.Fatalf("%s: unexpected html %s", lang, html)
		}
		return after
	}
	if block("plsql") != block("sql") || block("jsp") != block("html") {
		t.Error("alias is highlighted differently from its target")
	}
	for _, lang := range []string{"conf", "no-such-language"} {
		if strings.Contains(block(lang), "<span") {
			t.Errorf("%s is highlighted", lang)
		}
	}
}
