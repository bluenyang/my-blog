//go:build integration

package api_test

import (
	"cmp"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bluenyang/my-blog/apps/server/internal/api"
	"github.com/bluenyang/my-blog/apps/server/internal/content"
	"github.com/bluenyang/my-blog/apps/server/internal/dbtest"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
)

const mediaURL = "https://media.example.com"

// newDatabase는 스키마와 fixture가 들어 있는 DB를 만든다. pool은 테스트가 데이터를 바꾸는 데 쓴다.
func newDatabase(t *testing.T, fixture string) (databaseURL string, pool *pgxpool.Pool) {
	t.Helper()
	databaseURL = dbtest.New(t)
	m, err := store.NewMigrator(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Up(t.Context())
	if closeErr := m.Close(); err != nil || closeErr != nil {
		t.Fatalf("migrate: %v, close: %v", err, closeErr)
	}
	pool, err = pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec(t, pool, fixture)
	return databaseURL, pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func newReader(t *testing.T, databaseURL string) content.Reader {
	t.Helper()
	st, err := store.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return content.Reader{Store: st, MediaURL: mediaURL}
}

// serve는 진짜 HTTP 서버를 띄운다. HEAD와 304에서 본문을 빼는 것은 net/http가 하는 일이라 그것까지 지나가게 한다.
func serve(t *testing.T, reader api.SnapshotReader) (baseURL string) {
	t.Helper()
	server := httptest.NewServer(api.NewHandler(slog.New(slog.DiscardHandler), nil, reader))
	t.Cleanup(server.Close)
	return server.URL
}

type response struct {
	method string
	status int
	header http.Header
	body   []byte
}

// request는 헤더를 이름과 값의 쌍으로 받는다. 압축은 풀지 않는다.
func request(t *testing.T, method, url string, headers ...string) response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	client := &http.Client{Transport: &http.Transport{DisableCompression: true, DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{method, res.StatusCode, res.Header, body}
}

// getSnapshot은 성공한 응답만 돌려준다.
func getSnapshot(t *testing.T, baseURL, blog string) response {
	t.Helper()
	res := request(t, http.MethodGet, baseURL+"/v1/blogs/"+blog+"/snapshot")
	if res.status != http.StatusOK {
		t.Fatalf("status = %d: %s", res.status, res.body)
	}
	return res
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return v
}

// post는 글 한 행이다. 적지 않은 것은 발행한 공개 글의 기본값이 된다.
type post struct {
	blog, number, author, category int64
	series, position, cover        *int64
	status, visibility, text, toc  string
	summary                        *string
	published, updated             time.Time
	neverPublished                 bool
}

// addPost는 글의 id를 번호와 같게 둔다. 글마다 번호가 달라야 한다.
func addPost(t *testing.T, pool *pgxpool.Pool, p post) {
	t.Helper()
	var published *time.Time
	if !p.neverPublished {
		published = &p.published
	}
	exec(t, pool, `INSERT INTO posts (id, blog_id, number, slug, title, summary, status, visibility, author_id, category_id,
		series_id, series_position, cover_media_id, content_md, content_html, toc, reading_minutes, content_hash, published_at, updated_at)
		OVERRIDING SYSTEM VALUE
		VALUES ($1, $2, $1, $3 || '-slug', $3 || ' title', $4, $5, $6, $7, $8, $9, $10, $11, $3 || ' md', '<p>' || $3 || '</p>', $12, 3, 'LEAK-hash', $13, $14)`,
		p.number, cmp.Or(p.blog, 1), cmp.Or(p.text, "post"), p.summary, cmp.Or(p.status, "published"), cmp.Or(p.visibility, "public"),
		cmp.Or(p.author, 1), cmp.Or(p.category, 1), p.series, p.position, p.cover, cmp.Or(p.toc, "[]"), published, p.updated)
}
