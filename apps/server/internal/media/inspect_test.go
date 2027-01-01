package media_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
)

// SVG를 주소로 직접 열면 미디어 도메인에서 문서로 읽힌다. 브라우저가 스크립트를 돌릴 수 있는 것은 모두 거절해야 한다.
func TestInspectActiveSVG(t *testing.T) {
	t.Parallel()
	const open = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="10" height="10">`
	tests := []struct{ name, data string }{
		{"script", open + `<script>alert(1)</script></svg>`},
		{"접두어가 붙은 script", open + `<x:script xmlns:x="http://www.w3.org/2000/svg">alert(1)</x:script></svg>`},
		{"HTML의 script", open + `<script xmlns="http://www.w3.org/1999/xhtml" src="https://evil.example.com/a.js"/></svg>`},
		{"깊이 숨은 script", open + `<g><defs><g><script/></g></defs></g></svg>`},
		{"이벤트 속성", open + `<rect onclick="alert(1)"/></svg>`},
		{"애니메이션의 이벤트", open + `<animate onbegin="alert(1)" attributeName="x"/></svg>`},
		{"javascript 링크", open + `<a xlink:href="javascript:alert(1)"><text>x</text></a></svg>`},
		{"대소문자를 섞은 링크", open + `<a href="JaVaScRiPt:alert(1)"/></svg>`},
		{"엔티티로 적은 링크", open + `<a href="&#106;avascript&#58;alert(1)"/></svg>`},
		{"줄바꿈을 끼운 링크", open + `<a href="java&#10;script&#9;:alert(1)"/></svg>`},
		{"애니메이션으로 바꾸는 링크", open + `<a><set attributeName="href" to="javascript:alert(1)"/></a></svg>`},
		{"foreignObject", open + `<foreignObject><body xmlns="http://www.w3.org/1999/xhtml">x</body></foreignObject></svg>`},
		{"iframe", open + `<iframe xmlns="http://www.w3.org/1999/xhtml" src="https://evil.example.com"/></svg>`},
		{"엔티티에 숨긴 script", `<!DOCTYPE svg [<!ENTITY x "<script>alert(1)</script>">]>` + open + `&x;</svg>`},
		{"엔티티에 숨긴 링크", `<!DOCTYPE svg [<!ENTITY x "javascript:alert(1)">]>` + open + `<a href="&x;"/></svg>`},
		{"외부 엔티티", `<!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]>` + open + `<text>&x;</text></svg>`},
		// 브라우저는 문서 안의 DTD에 적힌 기본 속성을 요소에 붙인다
		{"DTD의 기본 속성", `<!DOCTYPE svg [<!ATTLIST svg onload CDATA "alert(1)">]>` + open + `</svg>`},
		// Firefox는 문서 안의 XSLT를 돌린다. 이름을 나눠 적으면 <script>가 원문에 나타나지 않는다
		{"data로 감싼 use", open + `<use href="data:image/svg+xml,x#y"/></svg>`},
		{"문서 안의 XSLT", `<?xml-stylesheet type="text/xsl" href="#x"?>` + open +
			`<xsl:stylesheet id="x" version="1.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"><xsl:template match="/">` +
			`<xsl:element name="scr{'ipt'}" namespace="http://www.w3.org/1999/xhtml">alert(1)</xsl:element>` +
			`</xsl:template></xsl:stylesheet></svg>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, err := media.Inspect([]byte(tt.data)); err == nil {
				t.Errorf("Inspect() = %+v, want an error for %s", got, tt.data)
			}
		})
	}
}

// 주소로 직접 열었을 때 다른 서버로 요청이 가거나 다른 곳으로 이어지면 안 된다.
func TestInspectOutsideReference(t *testing.T) {
	t.Parallel()
	const open = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="10" height="10">`
	tests := []struct {
		name, body string
		ok         bool
	}{
		{"밖의 이미지", `<image href="https://evil.example.com/a.png"/>`, false},
		{"xlink로 적은 밖의 이미지", `<image xlink:href="//evil.example.com/a.png"/>`, false},
		{"상대 주소", `<image href="other.svg"/>`, false},
		{"밖의 링크", `<a href="https://example.com"><text>x</text></a>`, false},
		{"조각의 기준을 바꿈", `<g xml:base="https://evil.example.com/a.svg"><use href="#p"/></g>`, false},
		{"애니메이션으로 바꾸는 주소", `<image><set attributeName="xlink:href" to="https://evil.example.com/a.png"/></image>`, false},
		{"HTML의 이미지", `<img xmlns="http://www.w3.org/1999/xhtml" srcset="https://evil.example.com/a.png 1x"/>`, false},
		{"HTML의 새로 고침", `<meta xmlns="http://www.w3.org/1999/xhtml" http-equiv="refresh" content="0;https://evil.example.com"/>`, false},
		{"속성의 url", `<rect fill="URL( 'https://evil.example.com/a.svg#x' )"/>`, false},
		{"style 속성의 url", `<rect style="fill:red;filter:url(//evil.example.com/a.svg#x)"/>`, false},
		{"두 번째 url", `<rect style="fill:url(#a);stroke:url(https://evil.example.com)"/>`, false},
		{"import", `<style>@import "https://evil.example.com/a.css";</style>`, false},
		{"주석으로 나눈 import", `<style>@imp<!-- x --><![CDATA[ort "https://evil.example.com/a.css";]]></style>`, false},
		{"요소로 나눈 import", `<style>@imp<g>x</g>ort "https://evil.example.com/a.css";</style>`, false},
		{"이스케이프한 url", `<style>.a { background: \75 rl(https://evil.example.com/a.png) }</style>`, false},
		{"이스케이프한 주소", `<rect fill="u\72l(\68ttps://evil.example.com/a.svg)"/>`, false},
		{"image-set", `<style>svg { background: image-set("https://evil.example.com/a.png" 1x) }</style>`, false},
		{"안을 가리킴", `<use xlink:href="#p"/><rect fill="url(#g)" style="mask: url( '#m' )"/><style>.a{fill:url("#g")}</style>`, true},
		{"안에 담은 이미지", `<image href="data:image/png;base64,AAAA"/><style>.a{background:url(data:image/png;base64,AAAA)}</style>`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, err := media.Inspect([]byte(open + tt.body + `</svg>`)); (err == nil) != tt.ok {
				t.Errorf("Inspect() = %+v, %v, want ok = %v", got, err, tt.ok)
			}
		})
	}
}

// 그림 도구가 흔히 남기는 것까지 거절하면 쓰던 이미지를 가져오지 못한다.
func TestInspectPlainSVG(t *testing.T) {
	t.Parallel()
	const data = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="20" height="10">
<style><![CDATA[.a > .b { fill: red }]]></style><defs><path id="p" d="M0 0"/></defs>
<use xlink:href="#p"/><a href="#p"><text>JavaScript &amp; on https://example.com</text></a></svg>`
	got, err := media.Inspect([]byte(data))
	if want := (media.Info{MIME: "image/svg+xml", Ext: "svg", Width: 20, Height: 10}); err != nil || got != want {
		t.Errorf("Inspect() = %+v, %v, want %+v", got, err, want)
	}
}

// hugePNG는 머리말에 적힌 크기만 큰 파일이다.
func hugePNG(t *testing.T, width, height uint32) []byte {
	t.Helper()
	data := bytes.Clone(directustest.PNG(t, 1, 1))
	// 서명(8) 길이(4) "IHDR"(4) 너비(4) 높이(4) 나머지(5) CRC(4)
	binary.BigEndian.PutUint32(data[16:], width)
	binary.BigEndian.PutUint32(data[20:], height)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

// extendedWebP는 VP8X 머리말에 그 크기를 적은 webp다.
func extendedWebP(width, height int) []byte {
	data := make([]byte, 30)
	copy(data, "RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00")
	for i := range 3 {
		data[24+i] = byte((width - 1) >> (8 * i) & 0xff)
		data[27+i] = byte((height - 1) >> (8 * i) & 0xff)
	}
	return data
}

// 파일은 작아도 펼치면 메모리를 다 쓰는 이미지는 종류와 상관없이 거절한다.
func TestInspectHugeSize(t *testing.T) {
	t.Parallel()
	if got, err := media.Inspect(extendedWebP(800, 600)); err != nil || got.Width != 800 || got.Height != 600 {
		t.Fatalf("webp: %+v, %v", got, err)
	}
	tests := []struct {
		name string
		data []byte
	}{
		{"png", hugePNG(t, 1<<30, 1<<30)},
		{"png 한도 바로 위", hugePNG(t, 8192, 8193)},
		{"webp", extendedWebP(1<<24, 1<<24)},
		{"svg 적힌 크기", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="2000000" height="2000000" viewBox="0 0 100 100"/>`)},
		{"svg 한쪽만 큼", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="2000000px" viewBox="0 0 100 100"/>`)},
		{"svg 실수를 넘는 크기", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1e999" height="1e999" viewBox="0 0 100 100"/>`)},
		{"svg 0에 가까운 viewBox", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" viewBox="0 0 1e-320 10"/>`)},
		// 비율로 구한 높이가 DB의 integer를 넘는다
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1000000" viewBox="0 0 1 1000000"/>`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, err := media.Inspect(tt.data); err == nil {
				t.Errorf("Inspect() = %+v, want an error", got)
			}
		})
	}
}

// 잘린 파일을 저장하면 내용 해시가 키라서 계속 깨진 채로 남는다.
func TestInspectTruncated(t *testing.T) {
	t.Parallel()
	var photo, moving bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 64, 64)), nil); err != nil {
		t.Fatal(err)
	}
	frame := image.NewPaletted(image.Rect(0, 0, 64, 64), color.Palette{color.Black, color.White})
	for i := range frame.Pix {
		frame.Pix[i] = uint8(i * i % 7 % 2)
	}
	if err := gif.EncodeAll(&moving, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"png": directustest.PNG(t, 64, 64), "jpeg": photo.Bytes(), "gif": moving.Bytes(),
		"webp": directustest.WebP(64, 64, photo.Bytes()),
		"svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"><g><path d="M0 0"/></g></svg>`),
	}
	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := media.Inspect(data); err != nil {
				t.Fatalf("whole file: %v", err)
			}
			for _, cut := range []int{len(data) / 4, len(data) / 2, len(data) * 3 / 4, len(data) - 1} {
				if got, err := media.Inspect(data[:cut]); err == nil {
					t.Errorf("%d of %d bytes: %+v, want an error", cut, len(data), got)
				}
			}
			// 어디에서 잘려도 패닉하지 않는다
			for n := range len(data) {
				_, _ = media.Inspect(data[:n])
			}
		})
	}
}

func TestInspectOtherTypes(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"json": `{"errors":[{"message":"forbidden"}]}`, "pdf": "%PDF-1.7\n", "bmp": "BM" + strings.Repeat("\x00", 60),
		"이미지인 척하는 html": "GIF89a<html><script>alert(1)</script>", "다른 xml": `<?xml version="1.0"?><html/>`,
	} {
		if got, err := media.Inspect([]byte(data)); err == nil {
			t.Errorf("%s: %+v, want an error", name, got)
		}
	}
}

// 변형본이 원본과 다른 그림이거나 저장소가 실패하면 올린 것으로 치지 않는다.
func TestSaveFailures(t *testing.T) {
	t.Parallel()
	original := directustest.PNG(t, 1000, 500)
	boom := errors.New("bucket is down")
	tests := []struct {
		name    string
		variant []byte
		bucket  media.Bucket
		want    string
	}{
		{"webp가 아님", original, memory{}, "got image/png"},
		{"너비가 다름", directustest.WebP(479, 240, original), memory{}, "got image/webp 479x240"},
		{"비율이 다름", directustest.WebP(480, 480, original), memory{}, "does not match"},
		{"올리지 못함", directustest.WebP(480, 240, original), brokenBucket{put: boom}, "bucket is down"},
		{"확인하지 못함", directustest.WebP(480, 240, original), brokenBucket{has: boom}, "bucket is down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			library := &media.Library{Bucket: tt.bucket, BlogID: 1}
			got, _, err := library.Save(t.Context(), func(_ context.Context, width int) ([]byte, error) {
				if width == 0 {
					return original, nil
				}
				return tt.variant, nil
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) || got.Key != "" {
				t.Errorf("Save() = %+v, %v, want %q", got, err, tt.want)
			}
		})
	}
}

type brokenBucket struct{ has, put error }

func (b brokenBucket) Has(context.Context, string) (bool, error)         { return false, b.has }
func (b brokenBucket) Put(context.Context, string, string, []byte) error { return b.put }
