// Package api는 blogd의 HTTP 경계다.
package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// readyTimeout은 준비됐는지 확인하는 시간이다. DB가 답하지 않아도 오케스트레이터가 기다리다 끊기 전에 답한다.
const readyTimeout = 2 * time.Second

// NewHandler는 모든 경로를 묶은 핸들러를 만든다. ready는 요청을 처리할 수 없으면 이유를 돌려준다.
func NewHandler(logger *slog.Logger, ready func(context.Context) error, reader SnapshotReader) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("GET /readyz", handleReady(logger, ready))
	mux.HandleFunc("/v1/blogs/{blog}/snapshot", handleSnapshot(logger, reader))
	mux.HandleFunc("/v1", notFound)
	mux.HandleFunc("/v1/", notFound)
	return logRequests(logger, mux)
}

// handleHealth는 프로세스가 요청을 받을 수 있는지만 답한다. 의존 서비스는 보지 않는다.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok\n")
}

// handleReady는 의존 서비스까지 준비됐는지 답한다. 이유에는 주소 같은 내부 값이 있어 로그에만 남긴다.
func handleReady(logger *slog.Logger, ready func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err := ready(ctx); err != nil {
			logger.WarnContext(ctx, "not ready", slog.Any("error", err))
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "not ready\n")
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	}
}

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		completed := false
		// 핸들러가 panic으로 끝나도 기록을 남긴다. panic 자체는 net/http가 처리한다
		defer func() {
			logRequest(logger, r, rec, time.Since(start), completed)
		}()
		next.ServeHTTP(rec, r)
		completed = true
	})
}

func logRequest(logger *slog.Logger, r *http.Request, rec *statusRecorder, duration time.Duration, completed bool) {
	// 상태 확인은 몇 초마다 오므로 평소에는 남기지 않는다
	level := slog.LevelInfo
	if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
		level = slog.LevelDebug
	}
	// 쿼리 문자열에는 남기면 안 되는 값이 있을 수 있어 경로만 적는다
	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Duration("duration", duration),
	}
	// 아무것도 보내지 못하고 중단됐으면 상태가 없다. 200으로 적으면 성공으로 세어진다
	if completed || rec.wrote {
		attrs = append(attrs, slog.Int("status", rec.status))
	}
	if !completed {
		level = slog.LevelError
		attrs = append(attrs, slog.Bool("aborted", true))
	}
	logger.LogAttrs(r.Context(), level, "request", attrs...)
}

// statusRecorder는 응답 상태를 기억한다.
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(status int) {
	// 1xx는 뒤에 진짜 응답이 온다. 101만 그 자체가 마지막 응답이다
	if !r.wrote && (status >= http.StatusOK || status == http.StatusSwitchingProtocols) {
		r.status = status
		r.wrote = true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

// FlushError는 아직 상태를 쓰지 않았으면 200이 나간다는 것을 기억한다.
func (r *statusRecorder) FlushError() error {
	r.wrote = true
	return http.NewResponseController(r.ResponseWriter).Flush()
}

// Unwrap은 http.ResponseController가 원래 writer를 찾게 한다.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
