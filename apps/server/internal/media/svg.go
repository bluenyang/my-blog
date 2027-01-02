package media

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var errNotSVG = errors.New("not svg")

// svgSize는 SVG의 크기를 읽는다. 주소로 직접 열면 미디어 도메인의 문서가 되므로,
// 스크립트가 돌 수 있거나 밖의 것을 불러오는 파일은 거절한다.
func svgSize(data []byte) (width, height int, err error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	root := true
	// css는 <style>의 글자를 모은다. 주석이나 CDATA로 나뉘어 있어도 브라우저는 이어 읽는다
	var css *strings.Builder
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) && !root {
			return width, height, nil
		}
		if err != nil {
			if root {
				return 0, 0, errNotSVG
			}
			return 0, 0, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			if root {
				if t.Name.Local != "svg" {
					return 0, 0, errNotSVG
				}
				width, height = svgRootSize(t)
				root = false
			}
			if css != nil {
				return 0, 0, errors.New("element in <style> is not allowed")
			}
			if err := checkSVGElement(t); err != nil {
				return 0, 0, err
			}
			if strings.EqualFold(t.Name.Local, "style") {
				css = &strings.Builder{}
			}
		case xml.EndElement:
			if css != nil {
				if err := checkCSS(css.String()); err != nil {
					return 0, 0, fmt.Errorf("<style>: %w", err)
				}
				css = nil
			}
		case xml.CharData:
			if css != nil {
				css.Write(t)
			}
		case xml.Directive:
			// 브라우저는 문서 안의 DTD에 적힌 기본 속성을 요소에 붙인다
			if bytes.ContainsRune(t, '[') {
				return 0, 0, errors.New("internal dtd is not allowed")
			}
		case xml.ProcInst:
			// 스타일시트와 XSLT를 부를 수 있다
			if t.Target != "xml" {
				return 0, 0, fmt.Errorf("processing instruction %s is not allowed", t.Target)
			}
		}
	}
}

func checkSVGElement(el xml.StartElement) error {
	element := strings.ToLower(el.Name.Local)
	switch element {
	case "script", "foreignobject", "iframe", "embed", "object":
		return fmt.Errorf("element <%s> is not allowed", el.Name.Local)
	}
	// srcset, poster, http-equiv처럼 밖을 부르는 길이 많다
	if el.Name.Space == "http://www.w3.org/1999/xhtml" {
		return fmt.Errorf("html element <%s> is not allowed", el.Name.Local)
	}
	for _, a := range el.Attr {
		name := strings.ToLower(a.Name.Local)
		value := strings.ToLower(strings.Join(strings.Fields(a.Value), ""))
		if strings.HasPrefix(name, "on") || strings.Contains(value, "javascript:") {
			return fmt.Errorf("attribute %s is not allowed", a.Name.Local)
		}
		switch name {
		case "href", "src", "base": // base는 #조각이 가리키는 문서를 바꾼다
			// <use>는 가져온 문서를 이 문서 안에 그린다
			if !insideRef(value) || (element == "use" && strings.HasPrefix(value, "data:")) {
				return fmt.Errorf("attribute %s points outside the file", a.Name.Local)
			}
		case "attributename":
			if target := value[strings.LastIndexByte(value, ':')+1:]; target == "href" || target == "src" {
				return fmt.Errorf("animating %s is not allowed", target)
			}
		default:
			// style뿐 아니라 fill, filter, mask 같은 속성도 url()을 받는다
			if err := checkCSS(a.Value); err != nil {
				return fmt.Errorf("attribute %s: %w", a.Name.Local, err)
			}
		}
	}
	return nil
}

// insideRef는 파일 밖을 부르지 않는 참조인지 본다.
func insideRef(ref string) bool {
	return ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "data:image/")
}

var (
	// cssEscape는 \75 같은 문자 번호나 \u 같은 글자다. 이렇게 나눠 적어도 브라우저는 url로 읽는다.
	cssEscape = regexp.MustCompile(`\\(?:([0-9a-fA-F]{1,6})\s?|([^0-9a-fA-F]))`)
	cssURL    = regexp.MustCompile(`url\(\s*["']?\s*([^"')]*)`)
)

func checkCSS(css string) error {
	css = strings.ToLower(cssEscape.ReplaceAllStringFunc(css, func(escape string) string {
		code, err := strconv.ParseInt(strings.TrimSpace(escape[1:]), 16, 32)
		if err != nil {
			return escape[1:]
		}
		return string(rune(code))
	}))
	// image-set()은 url() 없이 주소만 적어도 된다
	for _, rule := range []string{"@import", "image-set("} {
		if strings.Contains(css, rule) {
			return fmt.Errorf("%s is not allowed", rule)
		}
	}
	for _, match := range cssURL.FindAllStringSubmatch(css, -1) {
		if !insideRef(match[1]) {
			return errors.New("url() points outside the file")
		}
	}
	return nil
}

// svgRootSize는 width와 height를 쓰고, 없으면 viewBox의 크기를 쓴다. 브라우저도 이 순서로 정한다.
func svgRootSize(el xml.StartElement) (width, height int) {
	attrs := map[string]string{}
	for _, a := range el.Attr {
		attrs[a.Name.Local] = a.Value
	}
	w, h := pixels(attrs["width"]), pixels(attrs["height"])
	box := strings.FieldsFunc(attrs["viewBox"], func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
	if len(box) == 4 {
		bw, bh := pixels(box[2]), pixels(box[3])
		switch {
		case bw == 0 || bh == 0:
		case w == 0 && h == 0:
			w, h = bw, bh
		case w == 0:
			w = h * bw / bh
		case h == 0:
			h = w * bh / bw
		}
	}
	return int(math.Round(min(w, tooLarge))), int(math.Round(min(h, tooLarge)))
}

// tooLarge는 한도를 넘는 길이다. 더 큰 값은 정수로 바꿀 수 없을 수 있어 여기까지만 센다.
const tooLarge = maxPixels + 1

// pixels는 px이나 단위 없는 길이만 읽는다. 100%처럼 화면에 따라 달라지는 값은 없는 것으로 본다.
// 너무 큰 값은 없는 것으로 보지 않는다. viewBox의 크기로 바뀌어 한도를 지나가기 때문이다.
func pixels(s string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 64)
	if (err != nil && !errors.Is(err, strconv.ErrRange)) || math.IsNaN(n) || n < 0 {
		return 0
	}
	return min(n, tooLarge)
}
