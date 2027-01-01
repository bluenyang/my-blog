package directus_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
)

func client(server *directustest.Server) *directus.Client {
	c := directus.New(server.URL, "")
	c.RetryDelay = time.Millisecond
	return c
}

func TestContent(t *testing.T) {
	t.Parallel()
	content, err := client(directustest.New(t)).Content(t.Context(), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if got := []int{
		len(content.Users), len(content.Categories), len(content.Tags), len(content.Series),
		len(content.Navigations), len(content.Posts),
	}; !slices.Equal(got, []int{1, 2, 3, 1, 2, 5}) {
		t.Errorf("users, categories, tags, series, navigations, posts = %v", got)
	}
	if content.Settings == nil || !content.Settings.AllowCCL {
		t.Errorf("settings = %+v", content.Settings)
	}
	// 시간대가 없는 값은 한국 시간이다. 날짜가 바뀌는 시각으로 확인한다
	if got, want := content.Posts[0].PublishedAt.Time, time.Date(2025, 3, 1, 16, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("published at = %v, want %v", got, want)
	}
}

func TestRetry(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		status   int
		failures int
		requests int
		want     string // 비어 있으면 성공
	}{
		{"잠깐 실패", http.StatusBadGateway, 2, 3, ""},
		{"계속 실패", http.StatusServiceUnavailable, 100, 4, "status 503"},
		{"다시 해도 같은 오류", http.StatusForbidden, 100, 1, "status 403"},
		{"다른 곳으로 보냄", http.StatusFound, 100, 1, "status 302"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := directustest.New(t)
			left := tt.failures
			server.Break("/assets/asset-small", func(w http.ResponseWriter) {
				if left--; left < 0 {
					_, _ = w.Write([]byte("ok"))
					return
				}
				w.WriteHeader(tt.status)
			})
			_, err := client(server).Asset(t.Context(), "asset-small", nil)
			if (tt.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
			if n := len(server.Requests()); n != tt.requests {
				t.Errorf("requests = %d, want %d", n, tt.requests)
			}
		})
	}
}

func TestAssetID(t *testing.T) {
	t.Parallel()
	c := directus.New("https://directus.example.com/", "")
	tests := []struct{ src, id, width string }{
		{"https://directus.example.com/assets/abc", "abc", ""},
		{"https://directus.example.com/assets/abc.png?width=120", "abc", "120"},
		{"https://directus.example.com/assets/abc/name.png", "abc", ""},
		{"https://Directus.Example.com/assets/Abc", "Abc", ""},
		{"https://directus.example.com/assets/", "", ""},
		{"https://directus.example.com.evil.example/assets/abc", "", ""},
		{"https://images.example.com/abc.png", "", ""},
	}
	for _, tt := range tests {
		id, query, ok := c.AssetID(tt.src)
		if id != tt.id || query.Get("width") != tt.width || ok != (tt.id != "") {
			t.Errorf("AssetID(%q) = %q, %v, %v", tt.src, id, query, ok)
		}
	}
}
