package render

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

func (r *Result) resolveImage(n *ast.Image, resolve ResolveImage) {
	src := unescape(n.Destination)
	if resolve != nil {
		if image, ok := resolve(src); ok && validImageURL(image.URL) && image.Width > 0 && image.Height > 0 {
			if image.Srcset != "" && !validSrcset(image.Srcset) {
				image.Srcset = ""
			}
			n.SetAttributeString("resolved", image)
			return
		}
	}
	r.UnresolvedImages = append(r.UnresolvedImages, src)
}

func validImageURL(src string) bool {
	if src == "" || strings.ContainsAny(src, " \t\r\n\\") {
		return false
	}
	u, err := url.Parse(src)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != ""
	case "":
		return u.Host != "" || (u.Path != "" && !strings.HasPrefix(src, "//"))
	default:
		return false
	}
}

var descriptor = regexp.MustCompile(`^(?:[1-9][0-9]*w|[0-9]+(?:\.[0-9]+)?x)$`)

// bluemonday는 srcset 안의 개별 주소를 검사하지 않는다.
func validSrcset(srcset string) bool {
	for candidate := range strings.SplitSeq(srcset, ",") {
		parts := strings.Fields(candidate)
		if len(parts) == 0 || len(parts) > 2 || !validImageURL(parts[0]) || (len(parts) == 2 && !descriptor.MatchString(parts[1])) {
			return false
		}
	}
	return true
}

func imagesOnly(p ast.Node, source []byte) bool {
	found := false
	for node := p.FirstChild(); node != nil; node = node.NextSibling() {
		switch n := node.(type) {
		case *ast.Image:
			found = true
		case *ast.Text:
			if strings.TrimSpace(string(n.Value(source))) != "" {
				return false
			}
		default:
			return false
		}
	}
	return found
}

func standalone(p ast.Node) bool {
	if p.Kind() != ast.KindParagraph && p.Kind() != ast.KindTextBlock {
		return false
	}
	if grouped(p) {
		return true
	}
	if p.ChildCount() == 1 && p.FirstChild().Kind() == ast.KindImage {
		_, resolved := p.FirstChild().AttributeString("resolved")
		return resolved
	}
	return false
}

func grouped(p ast.Node) bool {
	_, ok := p.AttributeString("grouped")
	return ok
}

func renderParagraph(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if standalone(node) {
		if !entering {
			_ = w.WriteByte('\n')
		}
	} else if entering {
		_, _ = w.WriteString("<p>")
	} else {
		_, _ = w.WriteString("</p>\n")
	}
	return ast.WalkContinue, nil
}

func renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Image)
	alt := html.EscapeString(plainText(n, source))
	value, ok := n.AttributeString("resolved")
	if !ok {
		if grouped(n.Parent()) {
			alt = "<p>" + alt + "</p>\n"
		}
		_, _ = w.WriteString(alt)
		return ast.WalkSkipChildren, nil
	}
	image := value.(Image)
	figure := len(n.Title) > 0 && standalone(n.Parent())
	if figure {
		_, _ = w.WriteString("<figure>")
	}
	_, _ = fmt.Fprintf(w, `<img src="%s" alt="%s" width="%d" height="%d" loading="lazy" decoding="async"`, html.EscapeString(image.URL), alt, image.Width, image.Height)
	if image.Srcset != "" {
		_, _ = fmt.Fprintf(w, ` srcset="%s"`, html.EscapeString(image.Srcset))
	}
	_ = w.WriteByte('>')
	if figure {
		_, _ = fmt.Fprintf(w, "<figcaption>%s</figcaption></figure>", html.EscapeString(unescape(n.Title)))
	}
	return ast.WalkSkipChildren, nil
}
