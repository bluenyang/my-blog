//go:build integration

package api_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// 나가면 안 되는 값에는 모두 표식을 넣는다. 글자는 LEAK, id와 정렬 값 같은 숫자는 98765로 시작하고, 시각은 12시 34분 56초다.
var marks = []string{"LEAK", "98765", "12:34:56"}

const publicFixture = `
INSERT INTO users (id, nickname, avatar_key) OVERRIDING SYSTEM VALUE VALUES (9876501, '글쓴이', 'avatar.webp');
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy, license_note, content_version, next_post_number)
  OVERRIDING SYSTEM VALUE VALUES (9876501, 'mine', 't', '', 'https://mine.example.com', false, true, 'allow', 'LEAK-license', 5, 98765999);
INSERT INTO media (id, blog_id, key, content_hash, mime, width, height, alt, variants) OVERRIDING SYSTEM VALUE VALUES
  (9876501, 9876501, 'LEAK-original.png', 'LEAK-hash-1', 'image/png', 987651, 987652, '', '[{"key": "cover.webp", "width": 480, "height": 240}]');
INSERT INTO categories (id, blog_id, parent_id, slug, name, sort) OVERRIDING SYSTEM VALUE VALUES
  (9876501, 9876501, NULL, 'parent', 'P', 9876501), (9876502, 9876501, 9876501, 'child', 'C', 9876502);
INSERT INTO tags (id, blog_id, slug, name) OVERRIDING SYSTEM VALUE VALUES (9876501, 9876501, 'tag', 'T');
INSERT INTO series (id, blog_id, slug, name, description, cover_media_id) OVERRIDING SYSTEM VALUE VALUES (9876501, 9876501, 'series', 'S', '', 9876501);
INSERT INTO navigations (id, blog_id, label, sort) OVERRIDING SYSTEM VALUE VALUES (9876501, 9876501, 'menu', 9876501);`

// hiddenFixture는 공개 글 사이에 끼는 숨긴 글과, 모든 것이 표식인 다른 블로그다.
const hiddenFixture = `
INSERT INTO users (id, nickname, avatar_key) OVERRIDING SYSTEM VALUE VALUES (9876502, 'LEAK-user', 'LEAK-avatar');
INSERT INTO media (id, blog_id, key, content_hash, mime, width, height, alt, variants) OVERRIDING SYSTEM VALUE VALUES
  (9876502, 9876501, 'LEAK-hidden.png', 'LEAK-hash-2', 'image/png', 987651, 987652, 'LEAK-alt', '[{"key": "LEAK-hidden.webp", "width": 987651, "height": 987652}]'),
  (9876504, 9876501, 'LEAK-broken.png', 'LEAK-hash-3', 'image/png', 987651, 987652, 'LEAK-alt', '[]');
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy, license_note)
  OVERRIDING SYSTEM VALUE VALUES (9876502, 'LEAK-blog', 'LEAK-blog', 'LEAK-blog', 'https://LEAK-blog', true, true, 'allow', 'LEAK-license');
INSERT INTO media (id, blog_id, key, content_hash, mime, width, height, alt, variants) OVERRIDING SYSTEM VALUE VALUES
  (9876503, 9876502, 'LEAK-other.png', 'LEAK-hash-1', 'image/png', 987651, 987652, 'LEAK-alt', '[{"key": "LEAK-other.webp", "width": 987651, "height": 987652}]');
INSERT INTO categories (id, blog_id, slug, name, icon, sort) OVERRIDING SYSTEM VALUE VALUES (9876503, 9876502, 'LEAK-category', 'LEAK-category', 'LEAK-icon', 0);
INSERT INTO tags (id, blog_id, slug, name) OVERRIDING SYSTEM VALUE VALUES (9876503, 9876502, 'LEAK-tag', 'LEAK-tag');
INSERT INTO series (id, blog_id, slug, name, description, icon, cover_media_id) OVERRIDING SYSTEM VALUE VALUES
  (9876503, 9876502, 'LEAK-series', 'LEAK-series', 'LEAK-series', 'LEAK-icon', 9876503);
INSERT INTO navigations (id, blog_id, label, url, icon, sort) OVERRIDING SYSTEM VALUE VALUES (9876503, 9876502, 'LEAK-menu', '/LEAK-menu', 'LEAK-icon', 0);
INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (9876501, 30, '2026-01-02T12:34:56Z'), (9876502, 98765300, '2026-01-02T12:34:56Z');
INSERT INTO legacy_ids (blog_id, entity, directus_id, user_id, category_id, tag_id, series_id, post_id, navigation_id, media_id) VALUES
  (9876501, 'user', 'LEAK-legacy', 9876501, NULL, NULL, NULL, NULL, NULL, NULL),
  (9876501, 'category', 'LEAK-legacy', NULL, 9876501, NULL, NULL, NULL, NULL, NULL),
  (9876501, 'tag', 'LEAK-legacy', NULL, NULL, 9876501, NULL, NULL, NULL, NULL),
  (9876501, 'series', 'LEAK-legacy', NULL, NULL, NULL, 9876501, NULL, NULL, NULL),
  (9876501, 'post', 'LEAK-legacy', NULL, NULL, NULL, NULL, 1, NULL, NULL),
  (9876501, 'navigation', 'LEAK-legacy', NULL, NULL, NULL, NULL, NULL, 9876501, NULL),
  (9876501, 'media', 'LEAK-legacy', NULL, NULL, NULL, NULL, NULL, NULL, 9876501);`

func assertNoMarks(t *testing.T, body []byte) {
	t.Helper()
	for _, mark := range marks {
		if i := bytes.Index(body, []byte(mark)); i >= 0 {
			t.Errorf("%q leaked: ...%s...", mark, body[max(0, i-80):min(len(body), i+80)])
		}
	}
}

// 숨긴 글과 다른 블로그는 값이 보이지 않을 뿐 아니라, 있는지조차 지운 번호로만 알 수 있다.
func TestHiddenDataStaysInside(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, publicFixture)
	const mine, other = 9876501, 9876502
	mark := time.Date(2026, 1, 2, 12, 34, 56, 0, time.UTC)
	for i, number := range []int64{1, 2} {
		at := time.Date(2026, 1, 1+2*i, 0, 0, 0, 0, time.UTC)
		addPost(t, pool, post{
			blog: mine, number: number, author: mine, category: 9876502, series: new(int64(mine)), position: new(int64(1 + 9*i)),
			cover: new(int64(mine)), published: at, updated: at,
		})
	}
	exec(t, pool, "INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (9876501, 1, 9876501), (9876501, 2, 9876501)")
	base := serve(t, newReader(t, databaseURL))
	before := getSnapshot(t, base, "mine").body
	assertNoMarks(t, before)

	exec(t, pool, hiddenFixture)
	hidden := []post{
		// 변형본이 없는 표지는 공개 글에 쓰이면 오류다. 숨긴 글의 것은 아무 영향이 없어야 한다
		{number: 9876510, status: "draft", neverPublished: true, cover: new(int64(9876504))},
		{number: 9876511, status: "draft"}, // 발행했다가 되돌린 글
		{number: 9876512, visibility: "protected"},
		{number: 9876513, visibility: "protected", status: "draft", neverPublished: true},
		{number: 9876514, visibility: "protected", status: "deleted"},
		{number: 9876515, status: "deleted", neverPublished: true},
		{number: 20, status: "deleted"}, // 번호만 나간다
	}
	for i, p := range hidden {
		p.blog, p.category, p.series, p.position = mine, 9876502, new(int64(mine)), new(int64(2+i))
		hidden[i] = p
	}
	hidden = append(hidden,
		post{number: 9876520, blog: other, category: 9876503, series: new(int64(9876503)), position: new(int64(1))},
		post{number: 9876521, blog: other, category: 9876503, status: "deleted"},
	)
	for _, p := range hidden {
		p.author, p.text, p.summary, p.toc = 9876502, "LEAK-post", new("LEAK-summary"), `[{"anchor": "LEAK-toc", "title": "LEAK-toc", "level": 2}]`
		p.published, p.updated = mark, mark
		if p.cover == nil {
			p.cover = new(int64(9876502))
		}
		tag := int64(mine)
		if p.blog == other {
			p.cover, tag = new(int64(9876503)), 9876503
		}
		addPost(t, pool, p)
		exec(t, pool, "INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES ($1, $2, $3)", p.blog, p.number, tag)
	}

	after := getSnapshot(t, base, "mine").body
	assertNoMarks(t, after)
	// 글 수, 이전/다음, 시리즈가 하나라도 숨긴 글을 세면 달라진다
	want, got := decode[object](t, before), decode[object](t, after)
	want["goneNumbers"] = []any{20.0, 30.0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hidden posts changed the snapshot:\n%s\nwant goneNumbers [20, 30] and the rest of\n%s", after, before)
	}

	zipped := request(t, http.MethodGet, base+"/v1/blogs/mine/snapshot", "Accept-Encoding", "gzip")
	zr, err := gzip.NewReader(bytes.NewReader(zipped.body))
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := io.ReadAll(zr); err != nil || !bytes.Equal(plain, after) {
		t.Errorf("gzip body differs from the plain one: %v", err)
	}
	for name, values := range zipped.header {
		assertNoMarks(t, []byte(name+": "+strings.Join(values, ",")))
	}

	// 오류에도 테이블 이름이나 요청한 값이 나오지 않는다
	exec(t, pool, `ALTER TABLE posts RENAME TO "LEAK-table"`)
	for _, blog := range []string{"mine", "LEAK-unknown"} {
		assertNoMarks(t, request(t, http.MethodGet, base+"/v1/blogs/"+blog+"/snapshot").body)
	}
}

func TestGoneNumbers(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, emptyFixture+`
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy)
  OVERRIDING SYSTEM VALUE VALUES (2, 'other', 't', '', 'https://other.example.com', false, false, 'allow');
INSERT INTO users (id, nickname) OVERRIDING SYSTEM VALUE VALUES (1, 'u');
INSERT INTO categories (id, blog_id, slug, name, sort) OVERRIDING SYSTEM VALUE VALUES (1, 1, 'c', 'C', 0), (2, 2, 'c', 'C', 0);`)
	now := time.Now()
	for _, tt := range []struct {
		post
		tombstone bool
	}{
		{post: post{number: 40, status: "deleted"}},
		{post: post{number: 31, status: "deleted", neverPublished: true}},
		{post: post{number: 32, status: "deleted", visibility: "protected"}},
		{post: post{number: 33, status: "draft"}},
		{post: post{number: 34}},
		// 완전히 지운 흔적과 글이 함께 있으면 글의 상태가 먼저다
		{post: post{number: 10, status: "deleted"}, tombstone: true},
		{post: post{number: 35, status: "draft"}, tombstone: true},
		{post: post{number: 36}, tombstone: true},
		{post: post{number: 37, status: "deleted", visibility: "protected"}, tombstone: true},
		{post: post{number: 50, blog: 2, category: 2, status: "deleted"}},
	} {
		tt.published, tt.updated = now, now
		addPost(t, pool, tt.post)
		if tt.tombstone {
			exec(t, pool, "INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (1, $1, now())", tt.number)
		}
	}
	// 20번은 블로그 1에서 지워졌고 블로그 2에는 살아 있다. 51번은 반대다
	addPost(t, pool, post{number: 20, blog: 2, category: 2, published: now, updated: now})
	addPost(t, pool, post{number: 51, published: now, updated: now})
	exec(t, pool, "INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (1, 20, now()), (2, 51, now())")

	base := serve(t, newReader(t, databaseURL))
	for blog, want := range map[string][]int64{"empty": {10, 20, 40}, "other": {50, 51}} {
		got := decode[struct{ GoneNumbers []int64 }](t, getSnapshot(t, base, blog).body).GoneNumbers
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: gone = %v, want %v", blog, got, want)
		}
	}
}
