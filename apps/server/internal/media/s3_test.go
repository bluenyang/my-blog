package media_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/media"
)

// fakeS3는 버킷 하나에서 있는지 묻기와 올리기만 안다.
func fakeS3(t *testing.T) (endpoint string, headers map[string]http.Header) {
	t.Helper()
	var mu sync.Mutex
	headers = map[string]http.Header{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key, ok := strings.CutPrefix(r.URL.Path, "/blog-media/")
		switch {
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		case key == "" || (r.Method == http.MethodHead && headers[key] != nil):
			w.Header().Set("Last-Modified", "Sat, 01 Mar 2025 00:00:00 GMT")
			w.Header().Set("ETag", `"x"`)
		case r.Method == http.MethodPut:
			headers[key] = r.Header
			w.Header().Set("ETag", `"x"`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, headers
}

func TestS3(t *testing.T) {
	t.Parallel()
	endpoint, headers := fakeS3(t)
	cfg := media.S3Config{Endpoint: endpoint, Region: "us-east-1", Bucket: "blog-media", AccessKey: "a", SecretKey: "b"}
	bucket, err := media.OpenS3(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{false, true} {
		if got, err := bucket.Has(t.Context(), "blogs/1/x.png"); err != nil || got != want {
			t.Errorf("Has() = %v, %v, want %v", got, err, want)
		}
		if err := bucket.Put(t.Context(), "blogs/1/x.png", "image/png", []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	h := headers["blogs/1/x.png"]
	if h.Get("Content-Type") != "image/png" || !strings.Contains(h.Get("Cache-Control"), "immutable") {
		t.Errorf("headers = %v", h)
	}

	cfg.Bucket = "missing"
	if _, err := media.OpenS3(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing bucket error = %v", err)
	}
}
