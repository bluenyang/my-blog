package render_test

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

// contractAttrs는 docs/public/content-html.md에서 옮긴 허용 목록이다.
// 구현의 정책을 가져다 쓰면 같은 실수를 놓치므로 따로 적는다.
var contractAttrs = map[string]map[string]*regexp.Regexp{
	"h2": headingAttrs, "h3": headingAttrs, "h4": headingAttrs, "h5": headingAttrs, "h6": headingAttrs,
	"p": nil, "strong": nil, "em": nil, "blockquote": nil, "ul": nil, "code": nil, "figure": nil, "figcaption": nil,
	"table": nil, "thead": nil, "tbody": nil, "tr": nil, "sub": nil, "sup": nil, "ins": nil, "del": nil, "u": nil,
	"hr": nil, "br": nil, "kbd": nil, "mark": nil, "details": nil, "summary": nil,
	"ol":      {"start": regexp.MustCompile(`^\d{1,9}$`)},
	"li":      {"id": regexp.MustCompile(`^fn-[1-9]\d*$`)},
	"a":       {"href": nil, "id": regexp.MustCompile(`^fnref-[1-9]\d*(-[1-9]\d*)?$`)},
	"pre":     {"data-lang": regexp.MustCompile(`^[\p{L}\p{N}+#.\-]+$`), "data-filename": regexp.MustCompile(`^[^<>"\x00-\x1f]+$`)},
	"span":    {"class": nil},
	"aside":   {"data-callout": regexp.MustCompile(`^(note|tip|important|warning|caution)$`)},
	"div":     {"data-image-group": regexp.MustCompile(`^[1-4]$`)},
	"section": {"data-footnotes": regexp.MustCompile(`^$`)},
	"th":      cellAttrs, "td": cellAttrs,
	"input": {"type": regexp.MustCompile(`^checkbox$`), "checked": regexp.MustCompile(`^$`), "disabled": regexp.MustCompile(`^$`)},
	"img": {
		"src": nil, "alt": nil, "srcset": nil, "width": positive, "height": positive,
		"loading": regexp.MustCompile(`^lazy$`), "decoding": regexp.MustCompile(`^async$`),
	},
}

var (
	positive     = regexp.MustCompile(`^[1-9]\d*$`)
	headingAttrs = map[string]*regexp.Regexp{"id": regexp.MustCompile(`^[\p{L}\p{N}]+(-[\p{L}\p{N}]+)*$`)}
	cellAttrs    = map[string]*regexp.Regexp{
		"data-align": regexp.MustCompile(`^(left|center|right)$`), "colspan": positive, "rowspan": positive,
	}
	// 훅 요소가 속성 없이 남으면 web이 무엇인지 알 수 없다.
	requiredAttrs = map[string][]string{
		"h2": {"id"}, "h3": {"id"}, "h4": {"id"}, "h5": {"id"}, "h6": {"id"},
		"a": {"href"}, "span": {"class"}, "aside": {"data-callout"}, "div": {"data-image-group"},
		"section": {"data-footnotes"}, "input": {"type", "disabled"},
		"img": {"src", "alt", "width", "height", "loading", "decoding"},
	}
	voidTags = []string{"br", "hr", "img", "input"}
	// Chroma가 코드 줄과 바깥 상자에 쓰는 이름은 토큰 클래스가 아니다.
	wrapperClasses = []string{"", "bg", "chroma", "line", "ln", "lnt", "hl", "lntable", "lntd", "lnlinks", "cl"}
)

// images는 내준 주소를 기억해 결과의 주소가 모두 여기서 나왔는지 확인하게 한다.
type images map[string]render.Image

// "missing"으로 시작하는 주소는 찾지 못하고, "plain"으로 시작하는 주소에는 변형본이 없다.
func (seen images) resolve(src string) (render.Image, bool) {
	if src == "" || strings.HasPrefix(src, "missing") {
		return render.Image{}, false
	}
	name := src
	if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(src) {
		sum := fnv.New64a()
		_, _ = sum.Write([]byte(src))
		name = strconv.FormatUint(sum.Sum64(), 16)
	}
	image := render.Image{URL: "/media/" + name + ".webp", Width: 640, Height: 480}
	if !strings.HasPrefix(src, "plain") {
		image.Srcset = "/media/" + name + "-320.webp 320w, /media/" + name + ".webp 640w"
	}
	seen[image.URL] = image
	return image, true
}

// checker는 어긋난 점을 모두 모은다. 고친 뒤 다시 돌리는 횟수를 줄이기 위해서다.
type checker struct {
	problems []string
	images   images
	ids      map[string]bool
	headings []render.Heading
	// 그림이 든 제목의 id
	withImage map[string]bool
	// 본문에 있어야 할 각주 id
	targets []string
}

func (c *checker) addf(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

// checkContract는 결과 하나가 본문 HTML 계약을 지키는지 본다.
// 부분 문자열이 아니라 브라우저와 같은 규칙으로 읽은 트리를 검사한다.
func checkContract(result render.Result, seen images) []string {
	c := &checker{images: seen, ids: make(map[string]bool), withImage: make(map[string]bool)}
	root, err := parseFragment(result.HTML)
	if err != nil {
		return []string{err.Error()}
	}
	c.balanced(result.HTML, root)
	c.walk(root)
	for _, id := range c.targets {
		if !c.ids[id] {
			c.addf("footnote link points to missing id %q", id)
		}
	}
	if result.ReadingMinutes < 1 {
		c.addf("reading minutes = %d, want at least 1", result.ReadingMinutes)
	}
	return c.problems
}

// checkTOC는 목차와 본문 제목의 순서, 단계, 앵커, 글자가 모두 같은지 본다.
func checkTOC(result render.Result) []string {
	root, err := parseFragment(result.HTML)
	if err != nil {
		return []string{err.Error()}
	}
	c := &checker{ids: make(map[string]bool), withImage: make(map[string]bool), images: images{}}
	c.walk(root)
	same := func(got, want render.Heading) bool {
		if c.withImage[got.Anchor] {
			// alt는 앞뒤 빈칸을 떼고 쓰므로 그림이 든 제목은 빈칸을 빼고 비교한다.
			got.Title, want.Title = strings.ReplaceAll(got.Title, " ", ""), strings.ReplaceAll(want.Title, " ", "")
		}
		return got == want
	}
	if !slices.EqualFunc(c.headings, result.TOC, same) {
		return []string{fmt.Sprintf("toc = %+v, headings in html = %+v", result.TOC, c.headings)}
	}
	return nil
}

func parseFragment(content string) (*html.Node, error) {
	root := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(content), root)
	if err != nil {
		return nil, fmt.Errorf("parse output: %w", err)
	}
	for _, node := range nodes {
		root.AppendChild(node)
	}
	return root, nil
}

// 파서가 고쳐 읽으면 짝이 어긋나 있어도 트리는 멀쩡해 보인다.
// 그래서 원래 토큰열에 짝이 맞는지, 다시 쓴 토큰열과 같은지도 본다.
func (c *checker) balanced(content string, root *html.Node) {
	var open []string
	tokens := tokenize(content)
	for _, t := range tokens {
		switch t.Type {
		case html.StartTagToken:
			if !slices.Contains(voidTags, t.Data) {
				open = append(open, t.Data)
			}
		case html.EndTagToken:
			if len(open) == 0 || open[len(open)-1] != t.Data {
				c.addf("unexpected </%s>, open = %v", t.Data, open)
				return
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		c.addf("unclosed elements %v", open)
	}
	var again strings.Builder
	for node := range root.ChildNodes() {
		if err := html.Render(&again, node); err != nil {
			c.addf("render parsed output: %v", err)
			return
		}
	}
	if !slices.EqualFunc(tokens, tokenize(again.String()), func(a, b html.Token) bool {
		return a.Type == b.Type && a.Data == b.Data && slices.Equal(a.Attr, b.Attr)
	}) {
		c.addf("output changes when parsed again:\n%s", again.String())
	}
}

func tokenize(content string) []html.Token {
	var tokens []html.Token
	z := html.NewTokenizer(strings.NewReader(content))
	for z.Next() != html.ErrorToken {
		t := z.Token()
		if t.Type == html.SelfClosingTagToken {
			t.Type = html.StartTagToken
		}
		if n := len(tokens); n > 0 && t.Type == html.TextToken && tokens[n-1].Type == html.TextToken {
			tokens[n-1].Data += t.Data
			continue
		}
		tokens = append(tokens, t)
	}
	return tokens
}

func (c *checker) walk(parent *html.Node) {
	for node := range parent.ChildNodes() {
		switch node.Type {
		case html.TextNode:
		case html.ElementNode:
			c.element(node)
			c.walk(node)
		default:
			c.addf("unexpected node type %d: %q", node.Type, node.Data)
		}
	}
}

func (c *checker) element(node *html.Node) {
	allowed, ok := contractAttrs[node.Data]
	if !ok || node.Namespace != "" {
		c.addf("element <%s> (namespace %q) is not in the contract", node.Data, node.Namespace)
		return
	}
	values := make(map[string]string)
	for _, a := range node.Attr {
		pattern, ok := allowed[a.Key]
		switch {
		case !ok || a.Namespace != "":
			c.addf("attribute %s=%q on <%s> is not in the contract", a.Key, a.Val, node.Data)
		case pattern != nil && !pattern.MatchString(a.Val):
			c.addf("attribute %s=%q on <%s> has an unexpected value", a.Key, a.Val, node.Data)
		}
		if _, ok := values[a.Key]; ok {
			c.addf("duplicate attribute %s on <%s>", a.Key, node.Data)
		}
		values[a.Key] = a.Val
	}
	for _, key := range requiredAttrs[node.Data] {
		if _, ok := values[key]; !ok {
			c.addf("<%s> has no %s", node.Data, key)
		}
	}
	if id, ok := values["id"]; ok {
		if c.ids[id] {
			c.addf("duplicate id %q", id)
		}
		c.ids[id] = true
	}
	c.placement(node, values)
}

func (c *checker) placement(node *html.Node, values map[string]string) {
	switch node.Data {
	case "h2", "h3", "h4", "h5", "h6":
		c.headings = append(c.headings, render.Heading{
			Anchor: values["id"], Title: headingText(node), Level: int(node.Data[1] - '0'),
		})
		c.withImage[values["id"]] = len(find(node, "img")) > 0
	case "a":
		if !safeURL(values["href"], "http", "https", "mailto") {
			c.addf("unsafe href %q", values["href"])
		}
		if back, ok := strings.CutPrefix(values["href"], "#fnref-"); ok && textOf(node) == "↩" {
			c.targets = append(c.targets, "fnref-"+back)
		}
		if id, ok := values["id"]; ok {
			number := strings.Split(id, "-")[1]
			if values["href"] != "#fn-"+number || node.Parent.Data != "sup" {
				c.addf("footnote reference %q has href %q in <%s>", id, values["href"], node.Parent.Data)
			}
			c.targets = append(c.targets, "fn-"+number)
		}
	case "li":
		if _, ok := values["id"]; ok && (node.Parent.Data != "ol" || node.Parent.Parent.Data != "section") {
			c.addf("footnote %q is outside the footnote list", values["id"])
		}
	case "img":
		image, ok := c.images[values["src"]]
		if !ok {
			c.addf("img src %q did not come from the resolver", values["src"])
		}
		if ok && (values["srcset"] != image.Srcset || values["width"] != strconv.Itoa(image.Width) || values["height"] != strconv.Itoa(image.Height)) {
			c.addf("img attributes %v do not match %+v", values, image)
		}
	case "figure":
		img, caption := node.FirstChild, node.LastChild
		if img == nil || img.Data != "img" || img.NextSibling != caption || caption.Data != "figcaption" {
			c.addf("figure is not an image followed by a caption")
		}
	case "figcaption":
		if node.Parent.Data != "figure" {
			c.addf("figcaption outside a figure")
		}
	case "pre":
		if code := node.FirstChild; code == nil || code.Data != "code" || code.NextSibling != nil {
			c.addf("pre does not hold exactly one code element")
		}
	case "span":
		if node.Parent.Data != "code" || node.Parent.Parent == nil || node.Parent.Parent.Data != "pre" {
			c.addf("token span outside a code block")
		}
		if class := values["class"]; slices.Contains(wrapperClasses, class) || !isTokenClass(class) {
			c.addf("class %q is not a token class", class)
		}
	}
}

func isTokenClass(class string) bool {
	for _, name := range chroma.StandardTypes {
		if name == class {
			return true
		}
	}
	return false
}

// 브라우저는 주소 앞뒤의 제어 문자와 중간의 탭, 줄바꿈을 지우고 읽는다.
func safeURL(raw string, schemes ...string) bool {
	clean := strings.TrimFunc(raw, func(ch rune) bool { return ch <= ' ' })
	clean = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(clean)
	scheme, _, found := strings.Cut(clean, ":")
	if !found || strings.ContainsAny(scheme, "/?#") {
		return true
	}
	_, err := url.Parse(clean)
	return err == nil && slices.Contains(schemes, strings.ToLower(scheme))
}

// headingText는 제목을 눈에 보이는 글자로 바꾼다. 각주 번호는 제목의 일부가 아니다.
func headingText(node *html.Node) string {
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(parent *html.Node) {
		for n := range parent.ChildNodes() {
			switch {
			case n.Type == html.TextNode:
				text.WriteString(n.Data)
			case n.Data == "img":
				text.WriteString(attr(n, "alt"))
			case n.Data == "br" || n.Data == "hr":
				text.WriteByte(' ')
			case n.Data == "a" && strings.HasPrefix(attr(n, "id"), "fnref-"):
			default:
				visit(n)
			}
		}
	}
	visit(node)
	return strings.Join(strings.Fields(text.String()), " ")
}

func attr(node *html.Node, key string) string {
	for _, a := range node.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// find는 태그 이름이 같은 요소를 문서 순서대로 모은다.
func find(root *html.Node, tag string) []*html.Node {
	var found []*html.Node
	for node := range root.Descendants() {
		if node.Type == html.ElementNode && node.Data == tag {
			found = append(found, node)
		}
	}
	return found
}

func textOf(root *html.Node) string {
	var text strings.Builder
	for node := range root.Descendants() {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		}
	}
	return text.String()
}

// mustRender는 한 번 그린 결과가 계약과 목차, 반복 실행 조건을 모두 지키는지 확인하고 돌려준다.
func mustRender(t *testing.T, r *render.Renderer, markdown string) render.Result {
	t.Helper()
	result := renderTwice(t, r, markdown)
	for _, problem := range checkTOC(result) {
		t.Errorf("%s\nmarkdown: %q\nhtml: %s", problem, markdown, result.HTML)
	}
	return result
}

// renderTwice는 목차를 뺀 모든 조건을 확인한다.
func renderTwice(t *testing.T, r *render.Renderer, markdown string) render.Result {
	t.Helper()
	result, problems, err := inspect(r, markdown)
	if err != nil {
		t.Fatalf("render %q: %v", markdown, err)
	}
	for _, problem := range problems {
		t.Errorf("%s\nmarkdown: %q\nhtml: %s", problem, markdown, result.HTML)
	}
	return result
}

// inspect는 두 번 그려 계약에서 어긋난 점과 서로 다른 점을 모은다.
func inspect(r *render.Renderer, markdown string) (render.Result, []string, error) {
	seen := images{}
	result, err := r.Render(markdown, seen.resolve)
	if err != nil {
		return render.Result{}, nil, err
	}
	problems := checkContract(result, seen)
	again, err := r.Render(markdown, seen.resolve)
	if err != nil {
		return render.Result{}, nil, fmt.Errorf("second render: %w", err)
	}
	if !equalResult(result, again) {
		problems = append(problems, fmt.Sprintf("second render differs: %+v", again))
	}
	return result, problems, nil
}

func equalResult(a, b render.Result) bool {
	return a.HTML == b.HTML && a.ReadingMinutes == b.ReadingMinutes &&
		slices.Equal(a.TOC, b.TOC) && slices.Equal(a.UnresolvedImages, b.UnresolvedImages)
}
