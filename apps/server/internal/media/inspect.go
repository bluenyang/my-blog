// Package media는 이미지를 확인하고 저장소에 올린다.
package media

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // image.Decode가 읽을 형식을 등록한다
	_ "image/jpeg" // 위와 같다
	_ "image/png"  // 위와 같다
	"net/http"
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
	if err := checkSize(info.Width, info.Height); err != nil {
		return Info{}, fmt.Errorf("inspect %s: %w", info.MIME, err)
	}
	return info, nil
}

func checkSize(width, height int) error {
	if width < 1 || height < 1 {
		return fmt.Errorf("invalid size %dx%d", width, height)
	}
	if width > maxPixels/height {
		return fmt.Errorf("%dx%d is over %d pixels", width, height, maxPixels)
	}
	return nil
}

func rasterSize(data []byte) (width, height int, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if err := checkSize(cfg.Width, cfg.Height); err != nil {
		return 0, 0, err
	}
	// 머리말만 온전하고 내용이 잘린 파일이 있어 끝까지 읽어 본다
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return 0, 0, err
	}
	if format == "gif" && !gifEnds(data) {
		return 0, 0, errors.New("gif has no end mark")
	}
	return cfg.Width, cfg.Height, nil
}

// gifEnds는 블록을 차례로 건너뛰어 끝 표시까지 있는지 본다. image.Decode는 첫 프레임만 읽고,
// 모든 프레임을 펼치면 메모리를 프레임 수만큼 쓴다.
func gifEnds(data []byte) bool {
	// 서명(6) 너비(2) 높이(2) 표시(1) 배경(1) 비율(1)
	if len(data) < 13 {
		return false
	}
	pos := 13 + gifColors(data[10])
	for pos < len(data) {
		switch data[pos] {
		case 0x3b:
			return true
		case 0x21: // 확장: 종류(1)
			pos += 2
		case 0x2c: // 프레임: 자리와 크기(8) 표시(1) 색표 압축 단위(1)
			if pos+9 >= len(data) {
				return false
			}
			pos += 11 + gifColors(data[pos+9])
		default:
			return false
		}
		// 길이(1)와 내용이 되풀이되고 길이 0으로 끝난다
		for pos < len(data) && data[pos] != 0 {
			pos += 1 + int(data[pos])
		}
		pos++
	}
	return false
}

// gifColors는 표시에 적힌 색표의 바이트 수다.
func gifColors(flags byte) int {
	if flags&0x80 == 0 {
		return 0
	}
	return 3 << (flags&7 + 1)
}

var errWebP = errors.New("invalid webp")

// webpSize는 머리말에서 크기를 읽고 파일이 끝까지 왔는지 본다. 표준 라이브러리에 webp가 없어 그림은 펼쳐 보지 않는다.
func webpSize(data []byte) (width, height int, err error) {
	// "RIFF" 크기(4) "WEBP" 청크 이름(4) 청크 크기(4) 내용
	if len(data) < 30 || le(data[4:8])+8 != len(data) {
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
