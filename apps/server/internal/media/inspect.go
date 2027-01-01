// Package media는 이미지를 확인하고 저장소에 올린다.
package media

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // image.Decode가 읽을 형식을 등록한다
	_ "image/jpeg" // 위와 같다
	_ "image/png"  // 위와 같다
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// maxPixels는 펼쳤을 때의 크기 한도다. 작은 파일이 메모리를 다 쓰게 만들 수 있다.
const maxPixels = 64 << 20

// Info는 파일의 내용에서 알아낸 것이다. 서버가 보낸 헤더나 파일 이름은 믿지 않는다.
type Info struct {
	MIME, Ext     string
	Width, Height int
}

var extensions = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/gif":  "gif",
	"image/webp": "webp",
}

// Inspect는 블로그에 쓸 수 있는 이미지인지 확인하고 종류와 크기를 알아낸다. 중간에 잘린 파일은 거절한다.
func Inspect(data []byte) (Info, error) {
	mime := http.DetectContentType(data)
	info := Info{MIME: mime, Ext: extensions[mime]}
	var err error
	switch {
	case mime == "image/webp":
		info.Width, info.Height, err = webpSize(data)
	case info.Ext != "":
		info.Width, info.Height, err = rasterSize(data)
	default:
		info.MIME, info.Ext = "image/svg+xml", "svg"
		info.Width, info.Height, err = svgSize(data)
		if errors.Is(err, errNotSVG) {
			return Info{}, fmt.Errorf("unsupported file type %s", mime)
		}
	}
	if err != nil {
		return Info{}, fmt.Errorf("inspect %s: %w", info.MIME, err)
	}
	if info.Width < 1 || info.Height < 1 {
		return Info{}, fmt.Errorf("inspect %s: invalid size %dx%d", info.MIME, info.Width, info.Height)
	}
	return info, nil
}

func rasterSize(data []byte) (width, height int, err error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return 0, 0, fmt.Errorf("%dx%d is over %d pixels", cfg.Width, cfg.Height, maxPixels)
	}
	// 머리말만 온전하고 내용이 잘린 파일이 있어 끝까지 읽어 본다
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

var errWebP = errors.New("invalid webp")

// webpSize는 머리말에서 크기를 읽는다. 표준 라이브러리에 webp가 없고, 크기만 알면 된다.
func webpSize(data []byte) (width, height int, err error) {
	// "RIFF" 크기(4) "WEBP" 청크 이름(4) 청크 크기(4) 내용
	if len(data) < 30 || le(data[4:8])+8 > len(data) {
		return 0, 0, errWebP
	}
	body := data[20:]
	switch string(data[12:16]) {
	case "VP8 ":
		if !bytes.Equal(body[3:6], []byte{0x9d, 0x01, 0x2a}) {
			return 0, 0, errWebP
		}
		return le(body[6:8]) & 0x3fff, le(body[8:10]) & 0x3fff, nil
	case "VP8L":
		if body[0] != 0x2f {
			return 0, 0, errWebP
		}
		bits := le(body[1:5])
		return bits&0x3fff + 1, bits>>14&0x3fff + 1, nil
	case "VP8X":
		return le(body[4:7]) + 1, le(body[7:10]) + 1, nil
	default:
		return 0, 0, errWebP
	}
}

// le는 작은 자리부터 적힌 정수를 읽는다.
func le(b []byte) int {
	n := 0
	for i, v := range b {
		n |= int(v) << (8 * i)
	}
	return n
}

var errNotSVG = errors.New("not svg")

// svgSize는 SVG의 크기를 읽는다. 주소로 직접 열면 미디어 도메인에서 스크립트가 돌 수 있어 그런 파일은 거절한다.
func svgSize(data []byte) (width, height int, err error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	root := true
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
		el, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if root {
			if el.Name.Local != "svg" {
				return 0, 0, errNotSVG
			}
			width, height = svgRootSize(el)
			root = false
		}
		if err := checkSVGElement(el); err != nil {
			return 0, 0, err
		}
	}
}

func checkSVGElement(el xml.StartElement) error {
	switch strings.ToLower(el.Name.Local) {
	case "script", "foreignobject", "iframe", "embed", "object":
		return fmt.Errorf("element <%s> is not allowed", el.Name.Local)
	}
	for _, a := range el.Attr {
		name := strings.ToLower(a.Name.Local)
		value := strings.ToLower(strings.Join(strings.Fields(a.Value), ""))
		if strings.HasPrefix(name, "on") || strings.Contains(value, "javascript:") {
			return fmt.Errorf("attribute %s is not allowed", a.Name.Local)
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
	return int(math.Round(w)), int(math.Round(h))
}

// pixels는 px이나 단위 없는 길이만 읽는다. 100%처럼 화면에 따라 달라지는 값은 없는 것으로 본다.
func pixels(s string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 64)
	if err != nil || math.IsNaN(n) || n < 0 || n > 1<<20 {
		return 0
	}
	return n
}
