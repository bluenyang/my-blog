package render

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

var (
	language = regexp.MustCompile(`^[\p{L}\p{Nd}+#.\-]+$`)
	filename = regexp.MustCompile(`^[^\x00-\x1f\x7f<>"\[\]]+$`)
)

func codeInfo(node ast.Node, source []byte) (lang, name string) {
	fence, ok := node.(*ast.FencedCodeBlock)
	if !ok || fence.Info == nil {
		return "", ""
	}
	info := strings.TrimSpace(string(fence.Info.Value(source)))
	if before, after, found := strings.Cut(info, "["); found && strings.HasSuffix(after, "]") {
		if file := strings.TrimSuffix(after, "]"); filename.MatchString(file) {
			name = file
		}
		info = before
	}
	if fields := strings.Fields(info); len(fields) > 0 && language.MatchString(fields[0]) {
		lang = strings.ToLower(fields[0])
	}
	return lang, name
}

func (r nodes) renderCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	lang, name := codeInfo(node, source)
	_, _ = w.WriteString("<pre")
	if lang != "" {
		_, _ = fmt.Fprintf(w, ` data-lang="%s"`, lang)
	}
	if name != "" {
		_, _ = fmt.Fprintf(w, ` data-filename="%s"`, html.EscapeString(name))
	}
	_, _ = w.WriteString("><code>")
	code := string(node.Lines().Value(source))
	_, _ = w.WriteString(r.highlight(lang, code))
	_, _ = w.WriteString("</code></pre>\n")
	return ast.WalkSkipChildren, nil
}

// 언어 별칭은 분석기에만 적용하고 HTML에는 작성자가 쓴 이름을 남긴다.
func (r nodes) highlight(lang, code string) (output string) {
	switch lang {
	case "plsql":
		lang = "sql"
	case "jsp":
		lang = "html"
	case "", "conf":
		return html.EscapeString(code)
	}
	// Chroma는 토큰을 읽는 도중 문자열로도 panic한다. 실패한 블록만 원문으로 남긴다.
	defer func() {
		if recover() != nil {
			output = html.EscapeString(code)
		}
	}()
	lexer := lexers.Get(lang)
	if lexer != nil {
		it, err := lexer.Tokenise(nil, code)
		var buf strings.Builder
		if err != nil {
			return html.EscapeString(code)
		}
		tokens, ok := checkedTokens(it, code)
		if ok && r.formatter.Format(&buf, styles.Fallback, chroma.Literator(tokens...)) == nil {
			return buf.String()
		}
	}
	return html.EscapeString(code)
}

func codeFormatter() chroma.Formatter {
	return chromahtml.New(chromahtml.WithClasses(true), chromahtml.PreventSurroundingPre(true))
}

// 일부 분석기는 빈 토큰을 끝없이 내거나 원문에 없는 글자를 넣는다.
// 정상적인 빈 토큰도 있어 연속 횟수와 전체 개수를 함께 제한한다.
func checkedTokens(next chroma.Iterator, code string) ([]chroma.Token, bool) {
	var tokens []chroma.Token
	empty := 0
	for range 2*len(code) + 32 {
		token := next()
		if token == chroma.EOF {
			return tokens, code == ""
		}
		rest, ok := strings.CutPrefix(code, token.Value)
		if !ok {
			return nil, false
		}
		if token.Value == "" {
			empty++
			if empty > 16 {
				return nil, false
			}
		} else {
			empty = 0
		}
		code = rest
		tokens = append(tokens, token)
	}
	return nil, false
}
