package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/content"
)

// 콘텐츠가 같아도 응답 구조나 계산 방식이 바뀌면 올린다.
const snapshotShape = 1

type SnapshotReader interface {
	Snapshot(ctx context.Context, slug string, skip func(version int64, mediaURL string) bool) (*content.SiteSnapshot, error)
}

func handleSnapshot(logger *slog.Logger, reader SnapshotReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			problem(w, r, http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		slug := r.PathValue("blog")
		var tag string
		var unchanged bool
		snapshot, err := reader.Snapshot(ctx, slug, func(version int64, mediaURL string) bool {
			tag = snapshotETag(slug, version, mediaURL)
			unchanged = matchesETag(r.Header.Values("If-None-Match"), tag)
			return unchanged || r.Method == http.MethodHead
		})
		if errors.Is(err, content.ErrBlogNotFound) {
			problem(w, r, http.StatusNotFound)
			return
		}
		if err != nil {
			logger.ErrorContext(ctx, "read snapshot", slog.Any("error", err))
			problem(w, r, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("ETag", tag)
		if unchanged {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		compressed := acceptsGzip(r.Header.Values("Accept-Encoding"))
		var body bytes.Buffer
		if r.Method != http.MethodHead {
			if err := encodeSnapshot(&body, snapshot, compressed); err != nil {
				logger.ErrorContext(ctx, "encode snapshot", slog.Any("error", err))
				w.Header().Del("ETag")
				problem(w, r, http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if compressed {
			w.Header().Set("Content-Encoding", "gzip")
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		if _, err := body.WriteTo(w); err != nil {
			logger.ErrorContext(ctx, "write snapshot", slog.Any("error", err))
		}
	}
}

// 인코딩 실패를 500으로 보낼 수 있게 헤더를 쓰기 전에 끝낸다.
func encodeSnapshot(body *bytes.Buffer, snapshot *content.SiteSnapshot, compressed bool) error {
	var enc *json.Encoder
	var zw *gzip.Writer
	if compressed {
		zw = gzip.NewWriter(body)
		enc = json.NewEncoder(zw)
	} else {
		enc = json.NewEncoder(body)
	}
	enc.SetEscapeHTML(false)
	if err := enc.Encode(snapshot); err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	if zw != nil {
		if err := zw.Close(); err != nil {
			return fmt.Errorf("finish gzip: %w", err)
		}
	}
	return nil
}

func snapshotETag(slug string, version int64, mediaURL string) string {
	// 압축한 응답과 원문이 같은 약한 태그를 쓴다.
	key := fmt.Sprintf("%d\n%d\n%q\n%q", snapshotShape, version, slug, mediaURL)
	return fmt.Sprintf(`W/"%x"`, sha256.Sum256([]byte(key)))
}

func matchesETag(values []string, tag string) bool {
	want := strings.Trim(strings.TrimPrefix(tag, "W/"), `"`)
	if len(values) == 1 && strings.TrimSpace(values[0]) == "*" {
		return true
	}
	for _, value := range values {
		for value != "" {
			value = strings.TrimLeft(value, " \t,")
			// 따옴표 안의 쉼표도 태그의 일부다.
			value = strings.TrimPrefix(value, "W/")
			if !strings.HasPrefix(value, `"`) {
				break
			}
			opaque, rest, ok := strings.Cut(value[1:], `"`)
			if !ok {
				break
			}
			rest = strings.TrimLeft(rest, " \t")
			if rest != "" && rest[0] != ',' {
				break
			}
			if opaque == want {
				return true
			}
			value = rest
		}
	}
	return false
}

func acceptsGzip(values []string) bool {
	wildcard := false
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			name, params, hasParams := strings.Cut(part, ";")
			name = strings.TrimSpace(name)
			if !strings.EqualFold(name, "gzip") && name != "*" {
				continue
			}
			allowed := true
			if hasParams {
				key, weight, ok := strings.Cut(params, "=")
				q, err := strconv.ParseFloat(strings.TrimSpace(weight), 64)
				allowed = ok && strings.EqualFold(strings.TrimSpace(key), "q") && err == nil && q > 0 && q <= 1
			}
			if name != "*" {
				return allowed
			}
			wildcard = allowed
		}
	}
	return wildcard
}
