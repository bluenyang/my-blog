//go:build integration

package api_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/content"
)

// queryLog는 DB로 가는 메시지를 엿봐 실행한 쿼리를 센다. 읽는 쪽이 어떻게 만들어졌는지 몰라도 된다.
type queryLog struct {
	mu    sync.Mutex
	count int
}

func (l *queryLog) take() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.count
	l.count = 0
	return n
}

// watch는 databaseURL 앞에 중계 서버를 두고 그 주소를 준다.
func (l *queryLog) watch(t *testing.T, databaseURL string) string {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	upstream := u.Host
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			go l.relay(client, upstream)
		}
	}()
	u.Host = ln.Addr().String()
	return u.String()
}

func (l *queryLog) relay(client net.Conn, upstream string) {
	defer func() { _ = client.Close() }()
	var d net.Dialer
	server, err := d.DialContext(context.Background(), "tcp", upstream)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	go func() {
		_, _ = io.Copy(client, server)
		_ = client.Close()
	}()
	// 첫 메시지에만 종류가 없다. 그 뒤로는 종류 1바이트, 길이 4바이트, 내용이다
	for header := make([]byte, 4); ; header = make([]byte, 5) {
		if _, err := io.ReadFull(client, header); err != nil {
			return
		}
		body := make([]byte, binary.BigEndian.Uint32(header[len(header)-4:])-4)
		if _, err := io.ReadFull(client, body); err != nil {
			return
		}
		if len(header) == 5 {
			l.record(header[0], string(body))
		}
		if _, err := server.Write(append(header, body...)); err != nil {
			return
		}
	}
}

func (l *queryLog) record(kind byte, body string) {
	control := strings.HasPrefix(body, "begin") || strings.HasPrefix(body, "commit") || strings.HasPrefix(body, "rollback")
	// E는 준비한 쿼리의 실행, Q는 바로 실행하는 쿼리다
	if kind == 'E' || kind == 'Q' && !control {
		l.mu.Lock()
		l.count++
		l.mu.Unlock()
	}
}

const readFixture = emptyFixture + `
INSERT INTO users (id, nickname) OVERRIDING SYSTEM VALUE VALUES (1, 'u');
INSERT INTO categories (id, blog_id, slug, name, sort) OVERRIDING SYSTEM VALUE VALUES (1, 1, 'c', 'C', 0);`

func TestQueryCountIsFixed(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, readFixture)
	var log queryLog
	base := serve(t, newReader(t, log.watch(t, databaseURL)))
	target := base + "/v1/blogs/empty/snapshot"

	tag := getSnapshot(t, base, "empty").header.Get("ETag")
	few := log.take()
	if few < 2 {
		t.Fatalf("queries = %d: the relay does not see them", few)
	}
	exec(t, pool, `
INSERT INTO users (id, nickname) OVERRIDING SYSTEM VALUE SELECT n, 'u' || n FROM generate_series(2, 30) n;
INSERT INTO media (id, blog_id, key, content_hash, mime, width, height, alt, variants) OVERRIDING SYSTEM VALUE
  SELECT n, 1, 'k' || n, 'h' || n, 'image/gif', 1, 1, '', '[]' FROM generate_series(1, 30) n;
INSERT INTO tags (id, blog_id, slug, name) OVERRIDING SYSTEM VALUE SELECT n, 1, 't' || n, 'T' FROM generate_series(1, 30) n;
INSERT INTO series (id, blog_id, slug, name, description, cover_media_id) OVERRIDING SYSTEM VALUE SELECT n, 1, 's' || n, 'S', '', n FROM generate_series(1, 30) n;
INSERT INTO categories (id, blog_id, parent_id, slug, name, sort) OVERRIDING SYSTEM VALUE SELECT n, 1, 1, 'c' || n, 'C', n FROM generate_series(2, 30) n;
INSERT INTO navigations (blog_id, label, sort) SELECT 1, 'l', n FROM generate_series(1, 30) n;`)
	for n := int64(1); n <= 30; n++ {
		addPost(t, pool, post{number: n, author: n, category: n, series: &n, position: new(int64(1)), cover: &n, published: time.Now(), updated: time.Now()})
	}
	exec(t, pool, "INSERT INTO post_tags (blog_id, post_id, tag_id) SELECT 1, p.id, t.id FROM posts p CROSS JOIN tags t")
	if body := getSnapshot(t, base, "empty").body; bytes.Count(body, []byte(`"contentMd"`)) != 30 {
		t.Errorf("posts are missing: %s", body)
	}
	if many := log.take(); many != few {
		t.Errorf("queries = %d with 30 posts, %d with none", many, few)
	}

	// 본문이 필요 없으면 버전만 읽는다
	res := request(t, http.MethodHead, target)
	if n := log.take(); res.status != http.StatusOK || n != 1 {
		t.Errorf("HEAD = %d with %d queries, want 1", res.status, n)
	}
	res = request(t, http.MethodGet, target, "If-None-Match", tag)
	if n := log.take(); res.status != http.StatusNotModified || n != 1 {
		t.Errorf("conditional GET = %d with %d queries, want 1", res.status, n)
	}
}

// racingReader는 버전을 읽은 바로 뒤, 나머지를 읽기 전에 다른 트랜잭션을 끼워 넣는다.
type racingReader struct {
	content.Reader
	race func()
}

func (r racingReader) Snapshot(ctx context.Context, slug string, skip func(content.Revision) bool) (*content.SiteSnapshot, error) {
	return r.Reader.Snapshot(ctx, slug, func(rev content.Revision) bool {
		stop := skip(rev)
		r.race()
		return stop
	})
}

func TestSnapshotIsOneMoment(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, readFixture)
	now := time.Now()
	addPost(t, pool, post{number: 1, published: now, updated: now})
	reader := newReader(t, databaseURL)
	base := serve(t, reader)
	before := getSnapshot(t, base, "empty")

	racing := serve(t, racingReader{reader, sync.OnceFunc(func() {
		// 쿼리마다 읽는 테이블을 모두 바꾼다
		_, err := pool.Exec(context.Background(), `
BEGIN;
UPDATE blogs SET content_version = content_version + 1, title = 'changed';
UPDATE categories SET name = 'changed';
UPDATE users SET nickname = 'changed';
INSERT INTO tags (id, blog_id, slug, name) OVERRIDING SYSTEM VALUE VALUES (1, 1, 't', 'T');
INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (1, 1, 1);
INSERT INTO series (blog_id, slug, name, description) VALUES (1, 's', 'S', '');
INSERT INTO navigations (blog_id, label, sort) VALUES (1, 'l', 0);
INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (1, 9, now());
UPDATE posts SET title = 'changed';
COMMIT;`)
		if err != nil {
			t.Errorf("publish during the read: %v", err)
		}
	})})
	during := getSnapshot(t, racing, "empty")
	if !bytes.Equal(during.body, before.body) || during.header.Get("ETag") != before.header.Get("ETag") {
		t.Errorf("read mixes two versions: %s %s\nwant %s %s", during.header.Get("ETag"), during.body, before.header.Get("ETag"), before.body)
	}
	after := getSnapshot(t, racing, "empty")
	if version := decode[object](t, after.body)["contentVersion"]; version != 1.0 || after.header.Get("ETag") == before.header.Get("ETag") {
		t.Errorf("after publishing: version = %v, ETag = %s", version, after.header.Get("ETag"))
	}
}

func TestConditionalRequests(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, emptyFixture)
	c := loadContract(t)
	reader := newReader(t, databaseURL)
	target := serve(t, reader) + "/v1/blogs/empty/snapshot"
	tag := request(t, http.MethodGet, target).header.Get("ETag")
	strong := strings.TrimPrefix(tag, "W/")

	for _, tt := range []struct {
		name   string
		values []string
		status int
	}{
		{"받은 그대로", []string{tag}, http.StatusNotModified},
		{"강한 태그", []string{strong}, http.StatusNotModified},
		{"목록의 뒤", []string{`W/"old",` + tag}, http.StatusNotModified},
		{"나뉜 헤더", []string{`W/"old"`, tag}, http.StatusNotModified},
		{"별표", []string{"*"}, http.StatusNotModified},
		{"다른 태그", []string{`W/"old"`}, http.StatusOK},
		{"빈 값", []string{""}, http.StatusOK},
		{"따옴표 없음", []string{strings.Trim(strong, `"`)}, http.StatusOK},
		{"닫지 않음", []string{strings.TrimSuffix(tag, `"`)}, http.StatusOK},
		{"따옴표 안의 별표", []string{`"*"`}, http.StatusOK},
	} {
		headers := []string{"Accept-Encoding", "gzip"}
		for _, v := range tt.values {
			headers = append(headers, "If-None-Match", v)
		}
		res := request(t, http.MethodGet, target, headers...)
		if res.status != tt.status || res.header.Get("ETag") != tag {
			t.Errorf("%s: %d %s, want %d", tt.name, res.status, res.header.Get("ETag"), tt.status)
		}
		if res.status == http.StatusNotModified {
			c.check(t, res)
			if res.header.Get("Content-Encoding") != "" {
				t.Errorf("%s: 304 claims a content encoding", tt.name)
			}
		}
	}

	// 미디어 주소가 바뀌면 버전이 그대로여도 본문의 주소가 달라진다
	moved := reader
	moved.MediaURL = "https://new.example.com"
	if res := request(t, http.MethodGet, serve(t, moved)+"/v1/blogs/empty/snapshot", "If-None-Match", tag); res.status != http.StatusOK {
		t.Errorf("after moving media: %d", res.status)
	}
	for name, change := range map[string]string{
		"발행":          "content_version = content_version + 1",
		"같은 버전의 새 DB": "content_epoch = gen_random_uuid()",
	} {
		tag := request(t, http.MethodHead, target).header.Get("ETag")
		exec(t, pool, "UPDATE blogs SET "+change+" WHERE slug = 'empty'")
		if res := request(t, http.MethodGet, target, "If-None-Match", tag); res.status != http.StatusOK {
			t.Errorf("%s: %d", name, res.status)
		}
	}
}

func TestHeadAndEncoding(t *testing.T) {
	t.Parallel()
	databaseURL, _ := newDatabase(t, emptyFixture)
	target := serve(t, newReader(t, databaseURL)) + "/v1/blogs/empty/snapshot"
	for accept, encoding := range map[string]string{"gzip": "gzip", "gzip;q=0": "", "identity": "", "*;q=0": ""} {
		get := request(t, http.MethodGet, target, "Accept-Encoding", accept)
		head := request(t, http.MethodHead, target, "Accept-Encoding", accept)
		if got := get.header.Get("Content-Encoding"); got != encoding || (get.body[0] == '{') != (encoding == "") {
			t.Errorf("%s: encoding = %q, body starts with %q", accept, got, get.body[:1])
		}
		if head.status != http.StatusOK || len(head.body) != 0 {
			t.Errorf("%s: HEAD = %d %q", accept, head.status, head.body)
		}
		again := request(t, http.MethodHead, target, "If-None-Match", head.header.Get("ETag"))
		if again.status != http.StatusNotModified || len(again.body) != 0 {
			t.Errorf("%s: conditional HEAD = %d %q", accept, again.status, again.body)
		}
		for _, name := range []string{"ETag", "Cache-Control", "Vary", "Content-Type", "Content-Encoding"} {
			if head.header.Get(name) != get.header.Get(name) {
				t.Errorf("%s: HEAD %s = %q, GET = %q", accept, name, head.header.Get(name), get.header.Get(name))
			}
		}
	}
}
