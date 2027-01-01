// Package directus는 가져오기에 쓰는 Directus의 읽기 클라이언트다. GET만 보낸다.
package directus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// maxInFlight는 한꺼번에 보내는 요청 수다. 지금 사이트도 같은 Directus에서 글을 읽는다.
	maxInFlight = 4
	maxAttempts = 4
	pageSize    = 100
	maxJSON     = 32 << 20
	// MaxAsset은 받을 파일 하나의 한도다. 지금 가장 큰 이미지는 5.7MB다.
	MaxAsset = 32 << 20
)

// Client는 Directus 한 곳을 읽는다. 여러 고루틴이 함께 쓸 수 있다.
type Client struct {
	base  string
	token string
	http  *http.Client
	slots chan struct{}
	// assets는 글 안에서 파일 주소를 찾는다. 식별자와, 쿼리 앞까지의 나머지를 나눠 담는다.
	assets *regexp.Regexp
	// RetryDelay는 첫 재시도까지 기다리는 시간이다. 그다음부터 두 배씩 늘린다.
	RetryDelay time.Duration
}

// New는 baseURL의 Directus를 읽는 클라이언트를 만든다. 공개로 읽을 수 있으면 token은 비워 둔다.
func New(baseURL, token string) *Client {
	base := strings.TrimRight(baseURL, "/")
	return &Client{
		base:  base,
		token: token,
		http: &http.Client{
			Timeout: time.Minute,
			// 토큰을 다른 곳에 보내거나 로그인 화면을 내용으로 읽지 않는다
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slots:      make(chan struct{}, maxInFlight),
		assets:     regexp.MustCompile("(?i:" + regexp.QuoteMeta(base+"/assets/") + `)([\w-]+)([./][^\s?#()<>"'\\&\[\]]*)?`),
		RetryDelay: time.Second,
	}
}

// temporaryError는 다시 시도하면 나아질 수 있는 오류다.
type temporaryError struct{ err error }

func (e temporaryError) Error() string { return e.err.Error() }
func (e temporaryError) Unwrap() error { return e.err }

// get은 5xx, 429와 네트워크 오류일 때만 몇 번 다시 시도한다.
func (c *Client) get(ctx context.Context, path string, query url.Values, limit int64) ([]byte, error) {
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	delay := c.RetryDelay
	for attempt := 1; ; attempt++ {
		body, err := c.once(ctx, target, limit)
		if err == nil {
			return body, nil
		}
		if _, ok := errors.AsType[temporaryError](err); !ok || attempt == maxAttempts || ctx.Err() != nil {
			return nil, fmt.Errorf("directus: GET %s: %w", path, err)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("directus: GET %s: %w", path, ctx.Err())
		case <-time.After(delay):
			delay *= 2
		}
	}
}

func (c *Client) once(ctx context.Context, target string, limit int64) ([]byte, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		// url.Error에는 쿼리까지 들어 있어 길다. 경로는 get이 붙인다
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			err = urlErr.Err
		}
		return nil, temporaryError{err}
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		err := fmt.Errorf("status %d", res.StatusCode)
		if res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests {
			return nil, temporaryError{err}
		}
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, temporaryError{fmt.Errorf("read body: %w", err)}
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("response is over %d bytes", limit)
	}
	return body, nil
}

// list는 조건에 맞는 항목을 모두 읽는다.
// 서버가 한 번에 주는 수를 제한할 수 있어, 서버가 센 수만큼 받았는지 확인한다.
func list[T any](ctx context.Context, c *Client, path, fields string, filter url.Values) ([]T, error) {
	var items []T
	for {
		query := url.Values{
			"fields": {fields},
			"sort":   {"id"},
			"limit":  {strconv.Itoa(pageSize)},
			"offset": {strconv.Itoa(len(items))},
			"meta":   {"filter_count"},
		}
		for key, values := range filter {
			query[key] = values
		}
		body, err := c.get(ctx, path, query, maxJSON)
		if err != nil {
			return nil, err
		}
		var page struct {
			Data []T `json:"data"`
			Meta struct {
				FilterCount *int `json:"filter_count"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("directus: GET %s: decode: %w", path, err)
		}
		// 빠진 것을 빈 목록으로 읽으면 있던 것을 사라졌다고 보고 지운다
		if page.Data == nil {
			return nil, fmt.Errorf("directus: GET %s: no data in response", path)
		}
		if page.Meta.FilterCount == nil {
			return nil, fmt.Errorf("directus: GET %s: no filter_count in response", path)
		}
		want := *page.Meta.FilterCount
		items = append(items, page.Data...)
		if len(items) == want {
			return items, nil
		}
		if len(page.Data) == 0 || len(items) > want {
			return nil, fmt.Errorf("directus: GET %s: got %d items, want %d", path, len(items), want)
		}
	}
}

// Transform은 Directus가 이미지를 바꿔 주는 방법이다. Height가 있으면 가운데를 잘라 맞춘다.
type Transform struct {
	Width, Height int
}

// Asset은 파일의 내용을 읽는다. t가 nil이면 원본이다. SVG와 GIF는 t가 있어도 원본이 온다.
func (c *Client) Asset(ctx context.Context, id string, t *Transform) ([]byte, error) {
	var query url.Values
	if t != nil {
		// 지금 사이트가 쓰는 값과 같다
		query = url.Values{"width": {strconv.Itoa(t.Width)}, "format": {"webp"}, "quality": {"80"}}
		if t.Height > 0 {
			query.Set("height", strconv.Itoa(t.Height))
			query.Set("fit", "cover")
		}
	}
	return c.get(ctx, "/assets/"+url.PathEscape(id), query, MaxAsset)
}

// AssetID는 본문에 적힌 주소가 이 Directus의 파일이면 그 식별자를 준다. 주소 끝의 확장자나 이름은 무시한다.
func (c *Client) AssetID(src string) (id string, query url.Values, ok bool) {
	prefix := c.base + "/assets/"
	// 호스트 이름은 대소문자를 가리지 않는다
	if len(src) < len(prefix) || !strings.EqualFold(src[:len(prefix)], prefix) {
		return "", nil, false
	}
	u, err := url.Parse(src[len(prefix):])
	if err != nil {
		return "", nil, false
	}
	id, _, _ = strings.Cut(u.Path, "/")
	id, _, _ = strings.Cut(id, ".")
	return id, u.Query(), id != ""
}

// ReplaceAssets는 글자 안의 파일 주소를 바꾼다. 식별자 뒤의 이름은 버리고 쿼리는 남긴다.
// resolve가 모르는 파일은 그대로 둔다.
func (c *Client) ReplaceAssets(text string, resolve func(id string) (url string, ok bool)) string {
	return c.assets.ReplaceAllStringFunc(text, func(src string) string {
		if replaced, ok := resolve(c.assets.FindStringSubmatch(src)[1]); ok {
			return replaced
		}
		return src
	})
}

// Count는 글자 안에 이 Directus의 주소가 몇 번 나오는지 센다. http와 https, 대소문자를 가리지 않는다.
func (c *Client) Count(text string) int {
	_, host, _ := strings.Cut(c.base, "://")
	return strings.Count(strings.ToLower(text), "//"+strings.ToLower(host))
}
