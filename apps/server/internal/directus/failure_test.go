package directus_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
)

func TestTimeUnmarshal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, input, want string // want가 비어 있으면 0, "error"면 실패
	}{
		{"UTC로는 전날인 자정", `"2025-03-01T00:00:00"`, "2025-02-28T15:00:00Z"},
		{"UTC 날짜가 바뀌기 직전", `"2025-03-01T08:59:59"`, "2025-02-28T23:59:59Z"},
		{"UTC와 날짜가 같아지는 때", `"2025-03-01T09:00:00"`, "2025-03-01T00:00:00Z"},
		{"하루의 끝", `"2025-03-01T23:59:59"`, "2025-03-01T14:59:59Z"},
		{"해가 바뀌는 때", `"2025-01-01T00:00:00"`, "2024-12-31T15:00:00Z"},
		{"윤일", `"2024-02-29T03:00:00"`, "2024-02-28T18:00:00Z"},
		{"밀리초", `"2025-03-01T09:00:00.125"`, "2025-03-01T00:00:00.125Z"},
		{"UTC라고 적힘", `"2025-03-01T00:00:00.000Z"`, "2025-03-01T00:00:00Z"},
		{"다른 시간대가 적힘", `"2025-03-01T00:00:00-05:00"`, "2025-03-01T05:00:00Z"},
		{"null", `null`, ""},
		{"빈 값", `""`, ""},
		{"날짜만", `"2025-03-01"`, "error"},
		{"없는 날짜", `"2025-02-30T00:00:00"`, "error"},
		{"숫자", `1740787200`, "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got directus.Time
			err := got.UnmarshalJSON([]byte(tt.input))
			if (tt.want == "error") != (err != nil) {
				t.Fatalf("error = %v", err)
			}
			if err != nil {
				return
			}
			if text := got.Format(time.RFC3339Nano); got.IsZero() != (tt.want == "") || (tt.want != "" && text != tt.want) {
				t.Errorf("time = %s, want %q", text, tt.want)
			}
		})
	}
}

// 긴 목록도 요청 하나로 읽는다. 나눠 읽으면 그 사이에 바뀐 목록에서 숨긴 글을 놓칠 수 있다.
// 서버가 달라는 수보다 적게 주면 다 읽은 것으로 치지 않는다.
func TestContentLongList(t *testing.T) {
	t.Parallel()
	source := directustest.New(t)
	source.Edit("tags", func(items []directustest.Item) []directustest.Item {
		for i := range 250 {
			id := fmt.Sprintf("many-%d", i)
			items = append(items, directustest.Item{"id": id, "blog_id": "blog-1", "slug": id, "name": "많은 태그"})
		}
		return items
	})
	content, err := client(source).Content(t.Context(), "sample")
	if err != nil {
		t.Fatal(err)
	}
	if len(content.Tags) != 253 {
		t.Errorf("got %d tags, want 253", len(content.Tags))
	}
	read := map[string]int{}
	for _, request := range source.Requests() {
		path, _, _ := strings.Cut(request, "?")
		read[path]++
		if read[path] > 1 {
			t.Errorf("%s was read more than once", path)
		}
	}

	target, err := url.Parse(source.URL)
	if err != nil {
		t.Fatal(err)
	}
	capped := httptest.NewServer(&httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		query := r.Out.URL.Query()
		query.Set("limit", "100")
		r.Out.URL.RawQuery = query.Encode()
	}})
	t.Cleanup(capped.Close)
	if _, err := directus.New(capped.URL, "").Content(t.Context(), "sample"); err == nil || !strings.Contains(err.Error(), "got 100 items, want 253") {
		t.Errorf("capped server: error = %v", err)
	}
}

// 덜 읽은 목록을 전부로 알면 나머지를 사라진 것으로 보고 지운다.
func TestContentBadPage(t *testing.T) {
	t.Parallel()
	body := func(s string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { _, _ = w.Write([]byte(s)) }
	}
	tests := []struct {
		name   string
		answer func(http.ResponseWriter)
		want   string
	}{
		{"연결이 끊김", directustest.Truncate([]byte(`{"data":[`)), "unexpected EOF"},
		{"JSON이 잘림", body(`{"data":[{"id":"nav-root"`), "decode"},
		{"JSON이 아님", body(`<!doctype html><title>로그인</title>`), "decode"},
		{"종류가 다른 값", body(`{"data":[{"id":"x","sort_order":"first"}],"meta":{"filter_count":1}}`), "decode"},
		{"센 수보다 적음", body(`{"data":[],"meta":{"filter_count":2}}`), "got 0 items, want 2"},
		{"센 수보다 많음", body(`{"data":[{"id":"a"},{"id":"b"}],"meta":{"filter_count":1}}`), "got 2 items, want 1"},
		{"meta가 없음", body(`{"data":[]}`), "no filter_count"},
		{"센 수가 없음", body(`{"data":[],"meta":{}}`), "no filter_count"},
		{"data가 없음", body(`{"meta":{"filter_count":0}}`), "no data"},
		{"data가 null", body(`{"data":null,"meta":{"filter_count":0}}`), "no data"},
		{"인증 실패", func(w http.ResponseWriter) { w.WriteHeader(http.StatusUnauthorized) }, "status 401"},
		{"서버 오류", func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) }, "status 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := directustest.New(t)
			server.Break("/items/navigations", tt.answer)
			_, err := client(server).Content(t.Context(), "sample")
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "/items/navigations") {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// 답하지 않는 Directus를 기다리다가도 취소하면 바로 끝난다. 토큰은 오류에 나오지 않는다.
func TestContentSilentServer(t *testing.T) {
	t.Parallel()
	const token = "directus-token-for-test"
	arrived := make(chan string, 1)
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		arrived <- r.Header.Get("Authorization")
		<-stop
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(stop) })

	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		if got := <-arrived; got != "Bearer "+token {
			t.Errorf("authorization = %q", got)
		}
		cancel()
	}()
	start := time.Now()
	_, err := directus.New(server.URL, token).Content(ctx, "sample")
	if !errors.Is(err, context.Canceled) || time.Since(start) > 10*time.Second {
		t.Errorf("error = %v after %v", err, time.Since(start))
	}
	if strings.Contains(fmt.Sprint(err), token) {
		t.Errorf("error reveals the token: %v", err)
	}
}

func TestAssetTooLarge(t *testing.T) {
	t.Parallel()
	server := directustest.New(t)
	server.SetAsset("exact", make([]byte, directus.MaxAsset))
	server.SetAsset("over", make([]byte, directus.MaxAsset+1))
	if data, err := client(server).Asset(t.Context(), "exact", nil); err != nil || len(data) != directus.MaxAsset {
		t.Errorf("exact: %d bytes, %v", len(data), err)
	}
	server.Requests()
	if _, err := client(server).Asset(t.Context(), "over", nil); err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("over: error = %v", err)
	}
	// 큰 파일을 여러 번 다시 받지 않는다
	if n := len(server.Requests()); n != 1 {
		t.Errorf("over: %d requests, want 1", n)
	}
}

// 식별자 자리에 다른 경로를 적어도 /assets/ 밖을 읽지 않는다.
func TestAssetIDStaysInAssets(t *testing.T) {
	t.Parallel()
	c := directus.New("https://directus.example.com", "")
	for _, src := range []string{
		"https://directus.example.com/assets/../users",
		"https://directus.example.com/assets/%2e%2e%2fusers",
		"https://directus.example.com/assets/%2Fusers",
		"https://directus.example.com/assets?x=/assets/abc",
	} {
		if id, _, ok := c.AssetID(src); ok || id != "" {
			t.Errorf("AssetID(%q) = %q", src, id)
		}
	}
}

// 호스트 이름은 대소문자를 가리지 않으므로 이렇게 적은 주소도 Directus를 가리킨다.
func TestCount(t *testing.T) {
	t.Parallel()
	c := directus.New("https://directus.example.com", "")
	tests := []struct {
		text string
		want int
	}{
		{"https://blog.example.com/posts/1", 0},
		{"![](https://directus.example.com/assets/a) http://directus.example.com", 2},
		{"[파일](https://Directus.Example.com/assets/a)", 1},
	}
	for _, tt := range tests {
		if got := c.Count(tt.text); got != tt.want {
			t.Errorf("Count(%q) = %d, want %d", tt.text, got, tt.want)
		}
	}
}
