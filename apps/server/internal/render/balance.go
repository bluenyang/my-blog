package render

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// 표 밖으로 옮겨진 링크가 다시 다른 링크 안에 들어갈 수 있다.
// 거른 HTML이 다시 읽어도 같아야 그 트리를 목차에도 쓸 수 있다.
func (r *Renderer) balance(content string) (string, *html.Node, error) {
	for pass := range 4 {
		body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
		nodes, err := html.ParseFragment(strings.NewReader(content), body)
		if err != nil {
			return "", nil, fmt.Errorf("parse html: %w", err)
		}
		var buf strings.Builder
		for _, node := range nodes {
			body.AppendChild(node)
		}
		if pass == 0 {
			linkReferences(body)
		}
		for node := range body.ChildNodes() {
			if err := html.Render(&buf, node); err != nil {
				return "", nil, fmt.Errorf("write html: %w", err)
			}
		}
		if pass > 0 && buf.String() == content {
			return content, body, nil
		}
		var out strings.Builder
		if err := r.policy.SanitizeReaderToWriter(strings.NewReader(buf.String()), &out); err != nil {
			return "", nil, fmt.Errorf("sanitize content html: %w", err)
		}
		content = out.String()
	}
	return "", nil, nil
}
