// Package directustest는 시험에 쓰는 가짜 Directus다. test/fixtures/directus의 지어낸 내용을 준다.
package directustest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fixtureURL은 고정 데이터에 적어 둔 주소다. 답할 때 가짜 서버의 주소로 바꾼다.
const fixtureURL = "https://directus.example.com"

// Item은 컬렉션의 한 줄이다.
type Item = map[string]any

// Server는 떠 있는 가짜 Directus다.
type Server struct {
	URL string

	mu    sync.Mutex
	items map[string][]Item
	// assets는 원본이다. 변형본은 요청받은 너비로 만든다.
	assets map[string][]byte
	broken map[string]func(http.ResponseWriter)
	// requests는 받은 요청의 경로와 쿼리다.
	requests []string
}

// New는 가짜 서버를 띄운다. GET이 아닌 요청을 받으면 시험이 실패한다.
func New(t testing.TB) *Server {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../../test/fixtures/directus/content.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{broken: map[string]func(http.ResponseWriter){}}
	if err := json.Unmarshal(data, &s.items); err != nil {
		t.Fatal(err)
	}
	s.assets = map[string][]byte{
		"asset-wide":   PNG(t, 1000, 500),
		"asset-small":  PNG(t, 300, 200),
		"asset-avatar": PNG(t, 400, 400),
		"asset-moving": animation(t),
		"asset-vector": []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 360"><rect width="640" height="360"/></svg>`),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("directus got %s %s", r.Method, r.URL.Path)
			http.Error(w, "read only", http.StatusMethodNotAllowed)
			return
		}
		s.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Edit은 컬렉션의 내용을 바꾼다.
func (s *Server) Edit(collection string, edit func([]Item) []Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[collection] = edit(s.items[collection])
}

// Set은 항목 하나의 값을 바꾼다.
func (s *Server) Set(collection, id, field string, value any) {
	s.Edit(collection, func(items []Item) []Item {
		for _, item := range items {
			if item["id"] == id {
				item[field] = value
			}
		}
		return items
	})
}

// SetAsset은 원본 파일을 바꾼다. data가 nil이면 지운다.
func (s *Server) SetAsset(id string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if data == nil {
		delete(s.assets, id)
		return
	}
	s.assets[id] = data
}

// Break는 그 경로에 정해진 답 대신 fn을 부른다. nil이면 되돌린다.
func (s *Server) Break(path string, fn func(http.ResponseWriter)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broken[path] = fn
}

// Requests는 지금까지 받은 요청을 주고 비운다.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.requests
	s.requests = nil
	return list
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.URL.RequestURI())
	if fn := s.broken[r.URL.Path]; fn != nil {
		fn(w)
		return
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/assets/"); ok {
		s.serveAsset(w, r, id)
		return
	}
	name := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/"), "items/")
	items, ok := s.items[name]
	if !ok {
		http.Error(w, "no such collection", http.StatusForbidden)
		return
	}
	s.serveItems(w, r, items)
}

func (s *Server) serveItems(w http.ResponseWriter, r *http.Request, items []Item) {
	query := r.URL.Query()
	matched := []Item{}
	for _, item := range items {
		if matches(item, query) {
			matched = append(matched, item)
		}
	}
	offset, _ := strconv.Atoi(query.Get("offset"))
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 0 {
		limit = len(matched)
	}
	page := matched[min(offset, len(matched)):min(offset+limit, len(matched))]
	body, err := json.Marshal(map[string]any{"data": page, "meta": map[string]any{"filter_count": len(matched)}})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(bytes.ReplaceAll(body, []byte(fixtureURL), []byte(s.URL)))
}

// matches는 가져오기가 쓰는 filter[필드][_eq]와 filter[필드][_in]만 안다.
func matches(item Item, query map[string][]string) bool {
	for key, values := range query {
		rest, ok := strings.CutPrefix(key, "filter[")
		if !ok {
			continue
		}
		field, op, _ := strings.Cut(rest, "][")
		value := fmt.Sprint(item[field])
		switch op {
		case "_eq]":
			if value != values[0] {
				return false
			}
		case "_in]":
			if !slices.Contains(strings.Split(values[0], ","), value) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *Server) serveAsset(w http.ResponseWriter, r *http.Request, id string) {
	data, ok := s.assets[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	// 진짜 Directus처럼 SVG와 GIF는 바꾸지 않는다
	if width, _ := strconv.Atoi(r.URL.Query().Get("width")); width > 0 {
		if cfg, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && format == "png" {
			height, _ := strconv.Atoi(r.URL.Query().Get("height"))
			if height == 0 {
				height = (cfg.Height*width + cfg.Width/2) / cfg.Width
			}
			data = WebP(width, height, data)
		}
	}
	_, _ = w.Write(data)
}

// PNG는 그 크기의 그림을 만든다.
func PNG(t testing.TB, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func animation(t testing.TB) []byte {
	t.Helper()
	frame := image.NewPaletted(image.Rect(0, 0, 200, 100), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// WebP는 크기만 맞는 webp를 만든다. 표준 라이브러리로는 그림을 담을 수 없다. source가 다르면 내용도 다르다.
func WebP(width, height int, source []byte) []byte {
	body := append([]byte{0x2f}, le32((width-1)|(height-1)<<14)...)
	body = append(body, source[max(0, len(source)-32):]...)
	// 달라지는 부분이 끝에 있지 않은 파일도 구별한다
	sum := 0
	for _, b := range source {
		sum = sum*31 + int(b)
	}
	body = append(body, le32(sum)...)
	if len(body)%2 == 1 {
		body = append(body, 0)
	}
	out := []byte("RIFF")
	out = append(out, le32(len(body)+12)...)
	out = append(out, "WEBPVP8L"...)
	out = append(out, le32(len(body))...)
	return append(out, body...)
}

// le32는 작은 자리부터 적는다.
func le32(n int) []byte {
	return []byte{byte(n & 0xff), byte(n >> 8 & 0xff), byte(n >> 16 & 0xff), byte(n >> 24 & 0xff)}
}

// Truncate는 선언한 길이보다 짧게 보내 중간에 끊긴 응답을 만든다.
func Truncate(data []byte) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Length", strconv.Itoa(len(data)+1))
		_, _ = io.Copy(w, bytes.NewReader(data))
	}
}
