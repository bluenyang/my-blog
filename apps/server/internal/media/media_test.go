package media_test

import (
	"context"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
)

type memory map[string][]byte

func (m memory) Has(_ context.Context, key string) (bool, error) { return m[key] != nil, nil }

func (m memory) Put(_ context.Context, key, _ string, data []byte) error {
	m[key] = data
	return nil
}

func TestInspect(t *testing.T) {
	t.Parallel()
	png := directustest.PNG(t, 30, 20)
	webp := directustest.WebP(1000, 500, png)
	svg := func(attrs, body string) []byte {
		return []byte(`<?xml version="1.0"?><!-- x --><svg xmlns="http://www.w3.org/2000/svg" ` + attrs + `>` + body + `</svg>`)
	}
	tests := []struct {
		name string
		data []byte
		want media.Info
		err  string
	}{
		{"png", png, media.Info{MIME: "image/png", Ext: "png", Width: 30, Height: 20}, ""},
		{"잘린 png", png[:len(png)-20], media.Info{}, "unexpected EOF"},
		{"webp", webp, media.Info{MIME: "image/webp", Ext: "webp", Width: 1000, Height: 500}, ""},
		{"잘린 webp", webp[:len(webp)-1], media.Info{}, "invalid webp"},
		{"svg 크기", svg(`width="40.4px" height="20"`, ""), media.Info{MIME: "image/svg+xml", Ext: "svg", Width: 40, Height: 20}, ""},
		{"svg viewBox", svg(`width="100%" viewBox="0,0 640 360"`, ""), media.Info{MIME: "image/svg+xml", Ext: "svg", Width: 640, Height: 360}, ""},
		{"svg 너비만", svg(`width="320" viewBox="0 0 640 360"`, ""), media.Info{MIME: "image/svg+xml", Ext: "svg", Width: 320, Height: 180}, ""},
		{"크기 없는 svg", svg("", ""), media.Info{}, "invalid size"},
		{"스크립트가 든 svg", svg(`width="1" height="1"`, "<script/>"), media.Info{}, "not allowed"},
		{"이벤트가 든 svg", svg(`width="1" height="1" onload="x()"`, ""), media.Info{}, "not allowed"},
		{"html", []byte("<!doctype html><p>오류</p>"), media.Info{}, "unsupported file type text/html"},
		{"빈 파일", nil, media.Info{}, "unsupported file type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := media.Inspect(tt.data)
			if got != tt.want {
				t.Errorf("Inspect() = %+v, want %+v", got, tt.want)
			}
			if (tt.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tt.err)) {
				t.Errorf("error = %v, want %q", err, tt.err)
			}
		})
	}
}

func TestSave(t *testing.T) {
	t.Parallel()
	original := directustest.PNG(t, 1000, 500)
	var fetched []int
	get := func(_ context.Context, width int) ([]byte, error) {
		fetched = append(fetched, width)
		if width == 0 {
			return original, nil
		}
		return directustest.WebP(width, width/2, original), nil
	}
	bucket := memory{}
	library := &media.Library{Bucket: bucket, BlogID: 7}
	image, uploaded, err := library.Save(t.Context(), get)
	if err != nil {
		t.Fatal(err)
	}
	if uploaded != 4 || len(bucket) != 4 || !strings.HasPrefix(image.Key, "blogs/7/"+image.Hash) {
		t.Errorf("uploaded %d, bucket %d, key %q", uploaded, len(bucket), image.Key)
	}
	// 원본보다 넓은 1280 대신 원본의 너비까지만 만든다
	src, srcset := image.URLs("https://media.example.com/")
	if strings.Count(srcset, ",") != 2 || !strings.HasSuffix(srcset, src+" 1000w") || strings.Contains(srcset, image.Key) {
		t.Errorf("src = %q, srcset = %q", src, srcset)
	}

	// 이미 아는 이미지는 원본만 받아 확인한다
	library.Known = map[string]media.Image{image.Hash: image}
	fetched = nil
	if _, uploaded, err := library.Save(t.Context(), get); err != nil || uploaded != 0 || len(fetched) != 1 {
		t.Errorf("second save: uploaded %d, fetched %v, error %v", uploaded, fetched, err)
	}
	// 저장소에서 사라진 변형본은 다시 채운다
	delete(bucket, image.Variants[1].Key)
	if _, uploaded, err := library.Save(t.Context(), get); err != nil || uploaded != 1 {
		t.Errorf("save after loss: uploaded %d, error %v", uploaded, err)
	}
}
