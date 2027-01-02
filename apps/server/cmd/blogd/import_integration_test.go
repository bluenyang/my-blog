//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/bluenyang/my-blog/apps/server/internal/dbtest"
	"github.com/bluenyang/my-blog/apps/server/internal/directus/directustest"
)

// asMain이 있으면 테스트 바이너리가 blogd로 돈다. 종료 코드는 main이 정하므로 따로 띄워 본다.
const asMain = "BLOGD_TEST_AS_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(asMain) != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeS3는 버킷 blog-media에서 있는지 묻기와 올리기만 안다. files는 올린 파일의 수를 준다.
func fakeS3(t *testing.T) (endpoint string, files func() int) {
	t.Helper()
	var mu sync.Mutex
	keys := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key, ok := strings.CutPrefix(r.URL.Path, "/blog-media/")
		if ok && r.Method == http.MethodPut {
			keys[key] = true
		}
		if !ok || (key != "" && !keys[key]) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Last-Modified", "Sat, 01 Mar 2025 00:00:00 GMT")
		w.Header().Set("ETag", `"x"`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(keys)
	}
}

func TestImportCommand(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	source := directustest.New(t)
	endpoint, files := fakeS3(t)
	vars := map[string]string{
		"BLOGD_DATABASE_URL": databaseURL, "BLOGD_DIRECTUS_URL": source.URL, "BLOGD_DIRECTUS_TOKEN": "hunter2-directus",
		"BLOGD_S3_ENDPOINT": endpoint, "BLOGD_S3_BUCKET": "blog-media", "BLOGD_S3_ACCESS_KEY": "hunter2-access",
		"BLOGD_S3_SECRET_KEY": "hunter2-secret", "BLOGD_PUBLIC_MEDIA_URL": "https://media.example.com",
	}
	coverDir := t.TempDir()
	// blogd는 vars에 overrides를 덮어 실행한다. 어떤 결과든 비밀값이 나오면 실패한다
	blogd := func(wantCode int, overrides map[string]string, args ...string) (stdout, stderr string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
		// GOCOVERDIR이 없으면 -cover로 돌릴 때 경고가 stderr에 섞인다
		cmd.Env = []string{asMain + "=1", "GOCOVERDIR=" + coverDir}
		for _, set := range []map[string]string{vars, overrides} {
			for name, value := range set {
				cmd.Env = append(cmd.Env, name+"="+value)
			}
		}
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
			t.Fatal(err)
		}
		if code := cmd.ProcessState.ExitCode(); code != wantCode {
			t.Errorf("blogd %q exited with %d, want %d: %s", args, code, wantCode, &errOut)
		}
		assertNoPassword(t, out.String()+errOut.String(), databaseURL)
		return out.String(), errOut.String()
	}
	fails := func(wantCode int, want string, overrides map[string]string, args ...string) {
		t.Helper()
		if stdout, stderr := blogd(wantCode, overrides, args...); stdout != "" || !strings.Contains(stderr, want) {
			t.Errorf("blogd %q: stdout %q, stderr %q, want %q", args, stdout, stderr, want)
		}
	}
	run := []string{"import", "directus", "--blog", "sample"}

	fails(2, "usage:", nil, "import", "directus")
	fails(0, "usage:", nil, "import", "directus", "--help")
	fails(1, "BLOGD_S3_BUCKET: required", map[string]string{"BLOGD_S3_BUCKET": ""}, run...)
	fails(1, "schema is not migrated", nil, run...)
	migrateOutput(t, databaseURL, "up")
	fails(1, `bucket "missing"`, map[string]string{"BLOGD_S3_BUCKET": "missing"}, run...)
	fails(1, "blog not found", nil, "import", "directus", "--blog", "nope")
	source.Break("/items/posts", func(w http.ResponseWriter) { w.WriteHeader(http.StatusUnauthorized) })
	fails(1, "status 401", nil, run...)
	source.Break("/items/posts", nil)
	source.Break("/assets/asset-moving", func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) })
	fails(1, "asset-moving (post 2)", nil, run...)
	source.Break("/assets/asset-moving", nil)

	stdout, stderr := blogd(0, nil, run...)
	if stderr != "" || !strings.Contains(stdout, "바뀐 것이 있습니다.") || !strings.Contains(stdout, "3번: published, protected") {
		t.Errorf("first import: stdout %s, stderr %q", stdout, stderr)
	}
	// 그림 넷과 글쓴이의 사진, 변형본(1000px 그림 셋, 300px 그림 하나)
	if got := files(); got != 9 {
		t.Errorf("%d files in the bucket, want 9", got)
	}

	stdout, stderr = blogd(0, nil, append(run, "--json")...)
	var report map[string]any
	if err := json.Unmarshal([]byte(stdout), &report); err != nil || stderr != "" {
		t.Fatalf("json: %v, stdout %s, stderr %q", err, stdout, stderr)
	}
	if report["changed"] != false || report["contentVersion"] != 1.0 || report["uploaded"] != 0.0 {
		t.Errorf("second import = %s", stdout)
	}
	// 읽는 쪽이 null을 따로 다루지 않게 빈 목록도 배열이다
	for _, name := range []string{"skippedPosts", "hiddenPosts", "missingPosts", "kept", "sharedUsers", "emptyAlt", "leftovers"} {
		if _, ok := report[name].([]any); !ok {
			t.Errorf("%s = %v, want an array", name, report[name])
		}
	}

	conn, err := pgx.Connect(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	var posts int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM posts WHERE content_html LIKE '%https://media.example.com/blogs/1/%'`).Scan(&posts); err != nil || posts != 2 {
		t.Errorf("%d posts with images, error %v", posts, err)
	}
}
