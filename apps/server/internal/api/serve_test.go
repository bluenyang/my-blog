package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

// waitLimit은 멈춘 테스트를 끊기 위한 것이다. 순서를 맞추는 데 쓰지 않는다.
const waitLimit = 20 * time.Second

// closeNotifier는 listener가 닫힌 때를 알린다.
type closeNotifier struct {
	net.Listener
	once   sync.Once
	closed chan struct{}
}

func (l *closeNotifier) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() { close(l.closed) })
	return err
}

func listen(t *testing.T) *closeNotifier {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return &closeNotifier{Listener: ln, closed: make(chan struct{})}
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(waitLimit):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func TestServeFinishesInFlightRequest(t *testing.T) {
	ln := listen(t)
	started := make(chan struct{})
	release := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		if err := r.Context().Err(); err != nil {
			t.Errorf("request context = %v, want alive", err)
		}
		_, _ = io.WriteString(w, "done")
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, ln, handler, slog.New(slog.DiscardHandler)) }()

	type result struct {
		status int
		body   string
		err    error
	}
	responded := make(chan result, 1)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	go func() {
		res, err := client.Do(req)
		if err != nil {
			responded <- result{err: err}
			return
		}
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		responded <- result{res.StatusCode, string(body), err}
	}()

	receive(t, started, "request start")
	cancel()
	receive(t, ln.closed, "listener close")

	// 요청이 아직 처리 중이어도 새 연결은 받지 않는다
	var d net.Dialer
	if conn, err := d.DialContext(t.Context(), "tcp", ln.Addr().String()); err == nil {
		_ = conn.Close()
		t.Error("new connection accepted during shutdown")
	}
	select {
	case err := <-served:
		t.Fatalf("Serve() returned %v before the request finished", err)
	default:
	}

	releaseOnce()
	got := receive(t, responded, "response")
	if got.err != nil || got.status != http.StatusOK || got.body != "done" {
		t.Errorf("response = %+v, want 200 done", got)
	}
	if err := receive(t, served, "Serve"); err != nil {
		t.Errorf("Serve() error = %v, want nil", err)
	}
}

func TestServeListenerFailure(t *testing.T) {
	ln := listen(t)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- Serve(t.Context(), ln, http.NotFoundHandler(), slog.New(slog.DiscardHandler)) }()
	if err := receive(t, served, "Serve"); !errors.Is(err, net.ErrClosed) {
		t.Errorf("Serve() error = %v, want net.ErrClosed", err)
	}
}

// 유예 시간을 넘긴 요청은 끊고 오류로 알린다.
func TestServeGraceExceeded(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- serve(ctx, ln, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		}), slog.New(slog.DiscardHandler), 20*time.Millisecond)
	}()
	client := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String(), http.NoBody)
		if err == nil {
			var res *http.Response
			if res, err = http.DefaultClient.Do(req); err == nil {
				_ = res.Body.Close()
			}
		}
		client <- err
	}()
	select {
	case <-started:
	case err := <-client:
		t.Fatalf("request failed before it started: %v", err)
	}
	cancel()
	if err := <-result; !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("serve error = %v", err)
	}
	if err := <-client; err == nil {
		t.Error("client request was not cut off")
	}
}
