package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}

func ready(context.Context) error { return nil }

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody))
	return res
}

// logEntry는 로그가 정확히 한 줄인지 보고 그 내용을 돌려준다.
func logEntry(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	if n := strings.Count(buf.String(), "\n"); n != 1 {
		t.Fatalf("log lines = %d, want 1:\n%s", n, buf)
	}
	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("decode log %q: %v", buf, err)
	}
	return entry
}

func TestHandlerRoutes(t *testing.T) {
	h := NewHandler(slog.New(slog.DiscardHandler), ready, nil)
	tests := []struct {
		name, method, target string
		status               int
	}{
		{"상태 확인", http.MethodGet, "/healthz", http.StatusOK},
		{"준비 확인", http.MethodGet, "/readyz", http.StatusOK},
		{"모르는 경로", http.MethodGet, "/nope", http.StatusNotFound},
		{"하위 경로", http.MethodGet, "/healthz/x", http.StatusNotFound},
		{"잘못된 메서드", http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if res := do(t, h, tt.method, tt.target); res.Code != tt.status {
				t.Errorf("status = %d, want %d", res.Code, tt.status)
			}
		})
	}
}

func TestHealthBody(t *testing.T) {
	res := do(t, NewHandler(slog.New(slog.DiscardHandler), ready, nil), http.MethodGet, "/healthz")
	if got := res.Body.String(); got != "ok\n" {
		t.Errorf("body = %q, want %q", got, "ok\n")
	}
	if got := res.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("content type = %q", got)
	}
}

func TestAccessLog(t *testing.T) {
	var buf bytes.Buffer
	do(t, NewHandler(newLogger(&buf, slog.LevelInfo), ready, nil), http.MethodPost, "/missing?token=s3cret")

	// 쿼리 문자열은 어느 필드에도 없어야 한다
	for _, leak := range []string{"token", "s3cret"} {
		if strings.Contains(buf.String(), leak) {
			t.Errorf("log contains %q: %s", leak, &buf)
		}
	}
	entry := logEntry(t, &buf)
	want := map[string]any{
		"level": "INFO", "msg": "request", "method": "POST", "path": "/missing", "status": float64(http.StatusNotFound),
	}
	for key, v := range want {
		if entry[key] != v {
			t.Errorf("log[%q] = %v, want %v", key, entry[key], v)
		}
	}
	if d, ok := entry["duration"].(float64); !ok || d < 0 {
		t.Errorf("log[duration] = %v, want non-negative number", entry["duration"])
	}
}

func TestProbesLoggedAtDebugOnly(t *testing.T) {
	for _, path := range []string{"/healthz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			var buf bytes.Buffer
			do(t, NewHandler(newLogger(&buf, slog.LevelInfo), ready, nil), http.MethodGet, path)
			if buf.Len() != 0 {
				t.Errorf("log at info = %s, want none", &buf)
			}

			do(t, NewHandler(newLogger(&buf, slog.LevelDebug), ready, nil), http.MethodGet, path)
			if got := logEntry(t, &buf)["level"]; got != "DEBUG" {
				t.Errorf("level = %v, want DEBUG", got)
			}
		})
	}
}

// 이유는 로그에만 남고 응답에는 나오지 않는다.
func TestNotReady(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(newLogger(&buf, slog.LevelInfo), func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("ready called without a deadline")
		}
		return errors.New("dial db.internal")
	}, nil)
	res := do(t, h, http.MethodGet, "/readyz")
	if res.Code != http.StatusServiceUnavailable || res.Body.String() != "not ready\n" {
		t.Errorf("response = %d %q", res.Code, res.Body)
	}
	entry := logEntry(t, &buf)
	if entry["level"] != "WARN" || entry["error"] != "dial db.internal" {
		t.Errorf("log = %v", entry)
	}
}

func TestLoggedStatus(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    int
	}{
		{"명시한 상태", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }, http.StatusTeapot},
		{"본문만 씀", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hi") }, http.StatusOK},
		{"아무것도 안 씀", func(http.ResponseWriter, *http.Request) {}, http.StatusOK},
		{"본문 뒤의 상태는 무시", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "hi")
			w.WriteHeader(http.StatusInternalServerError)
		}, http.StatusOK},
		{"처음 상태가 남음", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			w.WriteHeader(http.StatusInternalServerError)
		}, http.StatusCreated},
		{"1xx 뒤의 진짜 상태", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.WriteHeader(http.StatusAccepted)
		}, http.StatusAccepted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			do(t, logRequests(newLogger(&buf, slog.LevelInfo), tt.handler), http.MethodGet, "/x")
			if got := logEntry(t, &buf)["status"]; got != float64(tt.want) {
				t.Errorf("logged status = %v, want %d", got, tt.want)
			}
		})
	}
}

func TestResponseControllerReachesWriter(t *testing.T) {
	h := logRequests(slog.New(slog.DiscardHandler), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("Flush() error = %v", err)
		}
	}))
	if res := do(t, h, http.MethodGet, "/x"); !res.Flushed {
		t.Error("underlying writer was not flushed")
	}
}

// flush하면 200이 나가므로, 그 뒤의 WriteHeader는 기록에 남지 않는다.
func TestLogRequestsFlush(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	rec := httptest.NewRecorder()
	logRequests(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
		w.WriteHeader(http.StatusInternalServerError)
	})).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody))

	if !rec.Flushed || rec.Code != http.StatusOK {
		t.Errorf("flushed = %v, code = %d", rec.Flushed, rec.Code)
	}
	if !strings.Contains(logs.String(), `"status":200`) {
		t.Errorf("log = %s", logs.String())
	}
}

// panic으로 끊긴 요청도 기록이 남고, panic은 그대로 올라간다.
func TestLogRequestsPanic(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	defer func() {
		if recover() == nil {
			t.Error("panic was swallowed")
		}
		if strings.Contains(logs.String(), `"status"`) {
			t.Errorf("unsent status logged: %s", logs.String())
		}
		for _, want := range []string{`"path":"/x"`, `"aborted":true`, `"level":"ERROR"`} {
			if !strings.Contains(logs.String(), want) {
				t.Errorf("log has no %s: %s", want, logs.String())
			}
		}
	}()
	logRequests(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody))
}

// 이미 보낸 상태는 그 뒤에 중단돼도 남는다.
func TestLogRequestsPanicAfterWrite(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	defer func() {
		_ = recover()
		if !strings.Contains(logs.String(), `"status":202`) || !strings.Contains(logs.String(), `"aborted":true`) {
			t.Errorf("log = %s", logs.String())
		}
	}()
	logRequests(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		panic("boom")
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody))
}

func TestStatusRecorderInformational(t *testing.T) {
	t.Parallel()

	for first, want := range map[int]int{http.StatusEarlyHints: http.StatusNotFound, http.StatusSwitchingProtocols: http.StatusSwitchingProtocols} {
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
		rec.WriteHeader(first)
		rec.WriteHeader(http.StatusNotFound)
		if rec.status != want {
			t.Errorf("after %d: status = %d, want %d", first, rec.status, want)
		}
	}
}
