package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Variant는 크기를 줄인 webp다. DB의 media.variants에 이 모양으로 저장한다.
type Variant struct {
	Key    string `json:"key"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Image는 저장소에 올린 이미지 하나다.
type Image struct {
	Key, Hash, MIME string
	Width, Height   int
	// Variants는 좁은 것부터 있다. SVG와 GIF에는 없다.
	Variants []Variant
}

// steps는 변형본의 너비다.
var steps = []int{480, 960, 1280}

// Fetch는 원본(width가 0)이나 그 너비의 webp를 준다.
type Fetch func(ctx context.Context, width int) ([]byte, error)

// Bucket은 이미지를 두는 곳이다.
type Bucket interface {
	Has(ctx context.Context, key string) (bool, error)
	Put(ctx context.Context, key, mime string, data []byte) error
}

// Library는 블로그 하나의 이미지를 올린다.
type Library struct {
	Bucket Bucket
	BlogID int64
	// Known은 이미 DB에 있는 이미지다. 키는 내용 해시. 변형본을 다시 받지 않는 데 쓴다.
	Known map[string]Image
}

// Save는 원본과 변형본을 올린다. 이미 있는 것은 올리지 않는다.
func (l *Library) Save(ctx context.Context, get Fetch) (image Image, uploaded int, err error) {
	data, err := get(ctx, 0)
	if err != nil {
		return Image{}, 0, err
	}
	info, err := Inspect(data)
	if err != nil {
		return Image{}, 0, err
	}
	hash := hashOf(data)
	image = Image{Key: l.key(hash, info.Ext), Hash: hash, MIME: info.MIME, Width: info.Width, Height: info.Height}
	uploaded, err = l.put(ctx, image.Key, info.MIME, data)
	if err != nil {
		return Image{}, uploaded, err
	}
	if known, ok := l.Known[hash]; ok && known.Key == image.Key {
		complete, err := l.complete(ctx, known)
		if err != nil {
			return Image{}, uploaded, err
		}
		if complete {
			return known, uploaded, nil
		}
	}
	// Directus는 SVG와 GIF를 바꾸지 않고 원본을 그대로 준다
	if info.Ext == "svg" || info.Ext == "gif" {
		return image, uploaded, nil
	}
	for _, width := range widths(info.Width) {
		n, err := l.saveVariant(ctx, get, &image, width)
		uploaded += n
		if err != nil {
			return Image{}, uploaded, fmt.Errorf("variant %d: %w", width, err)
		}
	}
	return image, uploaded, nil
}

// SaveOne은 변형본 없이 파일 하나만 올리고 키를 준다.
func (l *Library) SaveOne(ctx context.Context, data []byte) (key string, uploaded int, err error) {
	info, err := Inspect(data)
	if err != nil {
		return "", 0, err
	}
	key = l.key(hashOf(data), info.Ext)
	uploaded, err = l.put(ctx, key, info.MIME, data)
	return key, uploaded, err
}

func (l *Library) saveVariant(ctx context.Context, get Fetch, image *Image, width int) (uploaded int, err error) {
	data, err := get(ctx, width)
	if err != nil {
		return 0, err
	}
	info, err := Inspect(data)
	if err != nil {
		return 0, err
	}
	if info.MIME != "image/webp" || info.Width != width {
		return 0, fmt.Errorf("got %s %dx%d", info.MIME, info.Width, info.Height)
	}
	if !sameShape(info, image.Width, image.Height) {
		// 사진에 회전 정보가 있으면 변환하면서 세운다. 화면에 보이는 것도 그쪽이다
		if !sameShape(info, image.Height, image.Width) {
			return 0, fmt.Errorf("%dx%d does not match the original %dx%d", info.Width, info.Height, image.Width, image.Height)
		}
		image.Width, image.Height = image.Height, image.Width
	}
	key := l.key(hashOf(data), info.Ext)
	uploaded, err = l.put(ctx, key, info.MIME, data)
	if err != nil {
		return uploaded, err
	}
	image.Variants = append(image.Variants, Variant{Key: key, Width: info.Width, Height: info.Height})
	return uploaded, nil
}

// put은 키에 내용 해시가 있으므로 이미 있으면 내용도 같다고 본다.
func (l *Library) put(ctx context.Context, key, mime string, data []byte) (uploaded int, err error) {
	exists, err := l.Bucket.Has(ctx, key)
	if err != nil || exists {
		return 0, err
	}
	if err := l.Bucket.Put(ctx, key, mime, data); err != nil {
		return 0, err
	}
	return 1, nil
}

// complete는 변형본이 저장소에 모두 남아 있는지 본다.
func (l *Library) complete(ctx context.Context, image Image) (bool, error) {
	for _, v := range image.Variants {
		exists, err := l.Bucket.Has(ctx, v.Key)
		if err != nil || !exists {
			return false, err
		}
	}
	return true, nil
}

func (l *Library) key(hash, ext string) string {
	return fmt.Sprintf("blogs/%d/%s.%s", l.BlogID, hash, ext)
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// widths는 원본보다 크게 늘리지 않는다. 원본이 좁으면 마지막 것은 원본의 너비다.
func widths(original int) []int {
	var list []int
	for _, step := range steps {
		if step >= original {
			return append(list, original)
		}
		list = append(list, step)
	}
	return list
}

func sameShape(info Info, width, height int) bool {
	want := float64(info.Width) * float64(height) / float64(width)
	diff := float64(info.Height) - want
	return diff > -2 && diff < 2
}

// OriginalURL은 원본의 공개 주소다.
func (i Image) OriginalURL(base string) string { return strings.TrimRight(base, "/") + "/" + i.Key }

// URLs는 독자에게 보일 주소를 만든다. 변형본이 있으면 원본의 주소는 쓰지 않는다.
func (i Image) URLs(base string) (src, srcset string) {
	if len(i.Variants) == 0 {
		return i.OriginalURL(base), ""
	}
	base = strings.TrimRight(base, "/") + "/"
	list := make([]string, len(i.Variants))
	for n, v := range i.Variants {
		src = base + v.Key
		list[n] = fmt.Sprintf("%s %dw", src, v.Width)
	}
	return src, strings.Join(list, ", ")
}
