package api

import (
	"encoding/json"
	"net/http"
)

func notFound(w http.ResponseWriter, r *http.Request) {
	problem(w, r, http.StatusNotFound)
}

// 원인과 요청 값은 응답에 넣지 않는다.
func problem(w http.ResponseWriter, r *http.Request, status int) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_ = json.NewEncoder(w).Encode(struct {
			Type   string `json:"type"`
			Title  string `json:"title"`
			Status int    `json:"status"`
		}{"about:blank", http.StatusText(status), status})
	}
}
