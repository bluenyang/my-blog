// Package api는 blogd의 HTTP 경계다.
package api

import (
	"io"
	"log/slog"
	"net/http"
)

// NewHandler는 모든 경로를 묶은 핸들러를 만든다.
func NewHandler(_ *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	return mux
}

// handleHealth는 프로세스가 요청을 받을 수 있는지만 답한다. 의존 서비스는 보지 않는다.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok\n")
}
