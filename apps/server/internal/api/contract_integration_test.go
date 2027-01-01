//go:build integration

package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

type object = map[string]any

// contract는 openapi.yaml이다. 적히지 않은 필드를 거절하도록 고쳐 둔다.
type contract struct {
	doc      object
	compiler *jsonschema.Compiler
}

func loadContract(t *testing.T) contract {
	t.Helper()
	source, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var raw any
	if err := yaml.Unmarshal(source, &raw); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	closeSchemas(parsed)
	c := contract{parsed.(object), jsonschema.NewCompiler()}
	c.compiler.AssertFormat()
	if err := c.compiler.AddResource("openapi.json", parsed); err != nil {
		t.Fatal(err)
	}
	return c
}

// closeSchemas는 스키마를 쓰는 곳마다 적힌 필드만 받게 한다.
// allOf 안에서는 서로의 필드를 모르므로 합친 바깥에서 막는다.
func closeSchemas(v any) {
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			closeSchemas(item)
		}
	case object:
		if ref, ok := v["$ref"].(string); ok && strings.HasPrefix(ref, "#/components/schemas/") {
			v["unevaluatedProperties"] = false
		}
		for key, child := range v {
			if parts, ok := child.([]any); ok && key == "allOf" {
				for _, part := range parts {
					if _, isRef := part.(object)["$ref"]; !isRef {
						closeSchemas(part)
					}
				}
				continue
			}
			closeSchemas(child)
		}
	}
}

func (c contract) validate(t *testing.T, pointer string, body []byte) error {
	t.Helper()
	sch, err := c.compiler.Compile("openapi.json#" + pointer)
	if err != nil {
		t.Fatal(err)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return sch.Validate(v)
}

// check는 상태 코드에 적힌 헤더, 미디어 타입, 본문을 모두 본다.
func (c contract) check(t *testing.T, res response) {
	t.Helper()
	status := strconv.Itoa(res.status)
	responses := c.doc["paths"].(object)["/v1/blogs/{blog}/snapshot"].(object)[strings.ToLower(res.method)].(object)["responses"].(object)
	declared, ok := responses[status].(object)
	if !ok {
		t.Fatalf("status %s is not in the contract", status)
	}
	headers, _ := declared["headers"].(object)
	for name, header := range headers {
		h := header.(object)
		if ref, ok := h["$ref"].(string); ok {
			h = c.doc["components"].(object)["headers"].(object)[strings.TrimPrefix(ref, "#/components/headers/")].(object)
		}
		got := res.header.Get(name)
		if got == "" && h["required"] == true {
			t.Errorf("%s: required header %s is missing", status, name)
		}
		if want := h["schema"].(object)["const"]; want != nil && got != "" && got != want {
			t.Errorf("%s: %s = %q, want %q", status, name, got, want)
		}
	}
	media, ok := declared["content"].(object)
	if !ok {
		if len(res.body) != 0 {
			t.Errorf("%s: body = %q, want none", status, res.body)
		}
		return
	}
	mime := res.header.Get("Content-Type")
	if media[mime] == nil {
		t.Fatalf("%s: content type %q is not in the contract", status, mime)
	}
	pointer := "/paths/~1v1~1blogs~1%7Bblog%7D~1snapshot/" + strings.ToLower(res.method) + "/responses/" + status + "/content/" + strings.ReplaceAll(mime, "/", "~1") + "/schema"
	if err := c.validate(t, pointer, res.body); err != nil {
		t.Errorf("%s: %v", status, err)
	}
}

// equalJSON은 want를 JSON으로 바꿔 필드 하나까지 같은지 본다.
func equalJSON(t *testing.T, body []byte, want object) {
	t.Helper()
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, expected := decode[object](t, body), decode[object](t, encoded)
	for key := range expected {
		if !reflect.DeepEqual(got[key], expected[key]) {
			g, _ := json.MarshalIndent(got[key], "", " ")
			w, _ := json.MarshalIndent(expected[key], "", " ")
			t.Errorf("%s = %s\nwant %s", key, g, w)
		}
		delete(got, key)
	}
	if len(got) != 0 {
		t.Errorf("unexpected fields: %v", got)
	}
}

func with(base object, extra object) object {
	merged := object{}
	for _, part := range []object{base, extra} {
		for k, v := range part {
			merged[k] = v
		}
	}
	return merged
}

const fullFixture = `
INSERT INTO users (id, nickname, avatar_key) OVERRIDING SYSTEM VALUE VALUES (1, '글쓴이', 'avatars/1.webp');
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy, license_note, content_version)
  OVERRIDING SYSTEM VALUE VALUES (1, 'full', '제목', '소개', 'https://full.example.com', true, false, 'shareAlike', '안내', 7);
INSERT INTO media (id, blog_id, key, content_hash, mime, width, height, alt, variants) OVERRIDING SYSTEM VALUE VALUES
  (1, 1, 'photo.jpg', 'h1', 'image/jpeg', 2000, 1000, '사진',
   '[{"key": "photo-480.webp", "width": 480, "height": 240}, {"key": "photo-960.webp", "width": 960, "height": 480}]'),
  (2, 1, 'logo.svg', 'h2', 'image/svg+xml', 64, 32, '', '[]');
INSERT INTO categories (id, blog_id, parent_id, slug, name, icon, sort) OVERRIDING SYSTEM VALUE VALUES
  (1, 1, NULL, 'dev', '개발', 'code', 1), (2, 1, 1, 'go', 'Go', 'gopher', 2), (3, 1, NULL, 'misc', '기타', NULL, 3);
INSERT INTO tags (id, blog_id, slug, name) OVERRIDING SYSTEM VALUE VALUES (1, 1, 'a', 'A'), (2, 1, 'b', 'B'), (3, 1, 'c', 'C');
INSERT INTO series (id, blog_id, slug, name, description, icon, cover_media_id) OVERRIDING SYSTEM VALUE VALUES
  (1, 1, 'intro', '입문', '처음부터', 'book', 2);
INSERT INTO navigations (id, blog_id, parent_id, label, url, icon, sort) OVERRIDING SYSTEM VALUE VALUES
  (1, 1, NULL, '둘째', '/second', 'star', 2), (2, 1, NULL, '첫째', NULL, NULL, 1),
  (3, 1, 2, '하위 둘째', '/b', NULL, 2), (4, 1, 2, '하위 첫째', '/a', NULL, 1);
INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (1, 9, now());`

func TestFullSnapshot(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, fullFixture)
	seoul := time.FixedZone("KST", 9*60*60)
	same := time.Date(2026, 1, 2, 8, 30, 0, 0, seoul)
	// 시리즈 순번은 발행 순서와 반대고, 1번과 2번은 발행 시각이 같다
	addPost(t, pool, post{
		number: 1, text: "one", category: 2, series: new(int64(1)), position: new(int64(1)), cover: new(int64(1)), summary: new("요약"),
		toc: `[{"anchor": "a", "title": "가", "level": 2}, {"anchor": "b", "title": "나", "level": 3}]`, published: same, updated: same.Add(time.Hour),
	})
	addPost(t, pool, post{number: 2, text: "two", category: 1, summary: new("요약"), published: same, updated: same})
	addPost(t, pool, post{number: 3, text: "three", category: 2, series: new(int64(1)), position: new(int64(2)), published: same.Add(-time.Hour), updated: same})
	exec(t, pool, "INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (1, 1, 1), (1, 1, 2), (1, 2, 1)")

	res := getSnapshot(t, serve(t, newReader(t, databaseURL)), "full")
	loadContract(t).check(t, res)

	photo := object{
		"url": mediaURL + "/photo-960.webp", "width": 960, "height": 480, "alt": "사진",
		"srcset": mediaURL + "/photo-480.webp 480w, " + mediaURL + "/photo-960.webp 960w",
	}
	dev := object{"slug": "dev", "name": "개발", "icon": "code", "postCount": 3}
	golang := object{"slug": "go", "name": "Go", "icon": "gopher", "parentSlug": "dev", "postCount": 2}
	misc := object{"slug": "misc", "name": "기타", "postCount": 0}
	a, b, c := object{"slug": "a", "name": "A", "postCount": 2}, object{"slug": "b", "name": "B", "postCount": 1}, object{"slug": "c", "name": "C", "postCount": 0}
	series := object{
		"slug": "intro", "name": "입문", "description": "처음부터", "icon": "book", "postCount": 2,
		"cover": object{"url": mediaURL + "/logo.svg", "width": 64, "height": 32, "alt": "", "srcset": ""},
	}
	common := object{"author": object{"nickname": "글쓴이", "avatarUrl": mediaURL + "/avatars/1.webp"}, "readingMinutes": 3}
	one := with(common, object{
		"number": 1, "slug": "one-slug", "title": "one title", "summary": "요약", "category": golang, "series": series, "seriesPosition": 1,
		"publishedAt": "2026-01-01T23:30:00Z", "updatedAt": "2026-01-02T00:30:00Z", "tags": []any{a, b}, "cover": photo,
	})
	two := with(common, object{
		"number": 2, "slug": "two-slug", "title": "two title", "summary": "요약", "category": dev,
		"publishedAt": "2026-01-01T23:30:00Z", "updatedAt": "2026-01-01T23:30:00Z", "tags": []any{a},
	})
	three := with(common, object{
		"number": 3, "slug": "three-slug", "title": "three title", "category": golang, "series": series, "seriesPosition": 2,
		"publishedAt": "2026-01-01T22:30:00Z", "updatedAt": "2026-01-01T23:30:00Z", "tags": []any{},
	})
	equalJSON(t, res.body, object{
		"outcome": "ok", "contentVersion": 7, "postCount": 3, "goneNumbers": []any{9},
		"blogInfo": object{"slug": "full", "title": "제목", "description": "소개", "publicUrl": "https://full.example.com", "license": object{
			"code": "CC BY-NC-SA 4.0", "url": "https://creativecommons.org/licenses/by-nc-sa/4.0/", "commercialUse": false, "changePolicy": "shareAlike", "note": "안내",
		}},
		"categories": []any{dev, golang, misc}, "tags": []any{a, b, c}, "seriesList": []any{series},
		"navigation": []any{
			object{"label": "첫째", "children": []any{
				object{"label": "하위 첫째", "url": "/a", "children": []any{}}, object{"label": "하위 둘째", "url": "/b", "children": []any{}},
			}},
			object{"label": "둘째", "url": "/second", "icon": "star", "children": []any{}},
		},
		"posts": []any{
			with(two, object{"contentMd": "two md", "contentHtml": "<p>two</p>", "toc": []any{}, "seriesPosts": []any{}, "previous": one}),
			with(one, object{
				"contentMd": "one md", "contentHtml": "<p>one</p>", "seriesPosts": []any{one, three}, "previous": three, "next": two,
				"toc": []any{object{"anchor": "a", "title": "가", "level": 2}, object{"anchor": "b", "title": "나", "level": 3}},
			}),
			with(three, object{"contentMd": "three md", "contentHtml": "<p>three</p>", "toc": []any{}, "seriesPosts": []any{one, three}, "next": one}),
		},
	})
}

const emptyFixture = `
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy)
  OVERRIDING SYSTEM VALUE VALUES (1, 'empty', 't', '', 'https://empty.example.com', false, false, 'allow');`

func TestEmptyBlog(t *testing.T) {
	t.Parallel()
	databaseURL, _ := newDatabase(t, emptyFixture)
	res := getSnapshot(t, serve(t, newReader(t, databaseURL)), "empty")
	loadContract(t).check(t, res)
	equalJSON(t, res.body, object{
		"outcome": "ok", "contentVersion": 0, "postCount": 0,
		"blogInfo":   object{"slug": "empty", "title": "t", "description": "", "publicUrl": "https://empty.example.com"},
		"categories": []any{}, "tags": []any{}, "seriesList": []any{}, "navigation": []any{}, "goneNumbers": []any{}, "posts": []any{},
	})
}

// 선택 필드는 null이나 빈 문자열이 아니라 아예 없다.
func TestOptionalFieldsAreOmitted(t *testing.T) {
	t.Parallel()
	databaseURL, pool := newDatabase(t, emptyFixture+`
UPDATE blogs SET ccl_enabled = true;
INSERT INTO users (id, nickname) OVERRIDING SYSTEM VALUE VALUES (1, 'u');
INSERT INTO categories (id, blog_id, slug, name, sort) OVERRIDING SYSTEM VALUE VALUES (1, 1, 'c', 'C', 0);
INSERT INTO series (blog_id, slug, name, description) VALUES (1, 's', 'S', '');
INSERT INTO navigations (blog_id, label, sort) VALUES (1, 'l', 0);`)
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	addPost(t, pool, post{number: 1, published: day, updated: day})

	res := getSnapshot(t, serve(t, newReader(t, databaseURL)), "empty")
	loadContract(t).check(t, res)
	category := object{"slug": "c", "name": "C", "postCount": 1}
	equalJSON(t, res.body, object{
		"outcome": "ok", "contentVersion": 0, "postCount": 1, "tags": []any{}, "goneNumbers": []any{},
		"blogInfo": object{"slug": "empty", "title": "t", "description": "", "publicUrl": "https://empty.example.com", "license": object{
			"code": "CC BY-NC 4.0", "url": "https://creativecommons.org/licenses/by-nc/4.0/", "commercialUse": false, "changePolicy": "allow",
		}},
		"categories": []any{category},
		"seriesList": []any{object{"slug": "s", "name": "S", "description": "", "postCount": 0}},
		"navigation": []any{object{"label": "l", "children": []any{}}},
		"posts": []any{object{
			"number": 1, "slug": "post-slug", "title": "post title", "publishedAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-01-01T00:00:00Z",
			"readingMinutes": 3, "author": object{"nickname": "u"}, "category": category, "tags": []any{},
			"contentMd": "post md", "contentHtml": "<p>post</p>", "toc": []any{}, "seriesPosts": []any{},
		}},
	})
}

func TestErrorsFollowContract(t *testing.T) {
	t.Parallel()
	c := loadContract(t)
	databaseURL, pool := newDatabase(t, emptyFixture)
	base := serve(t, newReader(t, databaseURL))
	problem := func(res response, status int) {
		t.Helper()
		if res.status != status || res.header.Get("Content-Type") != "application/problem+json" || res.header.Get("ETag") != "" {
			t.Errorf("response = %d %v, want %d", res.status, res.header, status)
		}
		if err := c.validate(t, "/components/schemas/Problem", res.body); err != nil {
			t.Error(err)
		}
		equalJSON(t, res.body, object{"type": "about:blank", "title": http.StatusText(status), "status": status})
	}

	missing := request(t, http.MethodGet, base+"/v1/blogs/none/snapshot", "If-None-Match", "*")
	c.check(t, missing)
	problem(missing, http.StatusNotFound)
	head := request(t, http.MethodHead, base+"/v1/blogs/none/snapshot")
	c.check(t, head)
	if head.status != http.StatusNotFound {
		t.Errorf("HEAD = %d, want %d", head.status, http.StatusNotFound)
	}

	for _, slug := range []string{"%00", "a%00b", "%ff"} {
		problem(request(t, http.MethodGet, base+"/v1/blogs/"+slug+"/snapshot"), http.StatusNotFound)
	}

	post := request(t, http.MethodPost, base+"/v1/blogs/empty/snapshot")
	problem(post, http.StatusMethodNotAllowed)
	if allow := post.header.Get("Allow"); allow != "GET, HEAD" {
		t.Errorf("Allow = %q", allow)
	}

	// 버전은 읽히고 글을 읽다 실패한다
	exec(t, pool, "ALTER TABLE posts RENAME TO posts_moved")
	failed := request(t, http.MethodGet, base+"/v1/blogs/empty/snapshot", "Accept-Encoding", "gzip")
	c.check(t, failed)
	problem(failed, http.StatusInternalServerError)

	// HEAD도 버전을 읽지 못하면 500이다
	exec(t, pool, "ALTER TABLE blogs RENAME TO blogs_moved")
	head = request(t, http.MethodHead, base+"/v1/blogs/empty/snapshot")
	c.check(t, head)
	if head.status != http.StatusInternalServerError {
		t.Errorf("HEAD = %d, want %d", head.status, http.StatusInternalServerError)
	}
}

// 검사가 헐거우면 위의 테스트가 모두 통과한다. 깊은 곳까지 막는지 본다.
func TestContractCheckIsStrict(t *testing.T) {
	c := loadContract(t)
	const pointer = "/paths/~1v1~1blogs~1%7Bblog%7D~1snapshot/get/responses/200/content/application~1json/schema"
	const summary = `"number": 1, "slug": "", "title": "", "publishedAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-01-01T00:00:00Z",
		"readingMinutes": 1, "category": {"slug": "", "name": "", "postCount": 0}, "tags": [], "author": {"nickname": ""}`
	valid := `{"outcome": "ok", "contentVersion": 0, "postCount": 0, "blogInfo": {"slug": "", "title": "", "description": "", "publicUrl": ""},
		"categories": [], "tags": [], "seriesList": [], "navigation": [], "goneNumbers": [],
		"posts": [{` + summary + `, "contentHtml": "", "contentMd": "", "toc": [], "seriesPosts": [], "next": {` + summary + `}}]}`
	if err := c.validate(t, pointer, []byte(valid)); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"맨 위의 모르는 필드":    {`"outcome": "ok"`, `"outcome": "ok", "id": 1`},
		"물려받은 곳의 모르는 필드": {`"contentHtml": ""`, `"contentHtml": "", "status": "draft"`},
		"깊은 곳의 모르는 필드":   {`"nickname": ""`, `"nickname": "", "dexSubject": ""`},
		"요약에 들어간 본문":     {`"next": {`, `"next": {"contentMd": "", `},
		"없는 필수 필드":       {`"goneNumbers": [],`, ``},
		"null인 목록":       {`"tags": [], "seriesList"`, `"tags": null, "seriesList"`},
		"시각이 아닌 값":       {`2026-01-01T00:00:00Z`, `2026-01-01`},
	} {
		changed := strings.Replace(valid, change[0], change[1], 1)
		if changed == valid {
			t.Fatalf("%s: nothing changed", name)
		}
		if c.validate(t, pointer, []byte(changed)) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
