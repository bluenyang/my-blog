package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/config"
)

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func addrEnv(addr string) func(string) string {
	return env(map[string]string{"BLOGD_HTTP_ADDR": addr})
}

// downURL은 아무도 듣지 않는 DB를 가리킨다.
func downURL(t *testing.T) string {
	t.Helper()
	return "postgres://blogd:hunter2@" + freeAddr(t) + "/blogd?sslmode=disable"
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"version"}, env(nil), &stdout, &stderr); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if got, want := stdout.String(), version+"\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", &stderr)
	}
}

func TestRunUsage(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want error
	}{
		{"인자 없음", nil, errUsage},
		{"모르는 명령", []string{"nope"}, errUsage},
		{"남는 인자", []string{"version", "extra"}, errUsage},
		{"migrate만", []string{"migrate"}, errUsage},
		{"모르는 migrate", []string{"migrate", "redo"}, errUsage},
		{"migrate의 남는 인자", []string{"migrate", "up", "extra"}, errUsage},
		{"import만", []string{"import"}, errUsage},
		{"블로그 없는 import", []string{"import", "directus"}, errUsage},
		{"import의 모르는 플래그", []string{"import", "directus", "--nope"}, errUsage},
		{"import의 남는 인자", []string{"import", "directus", "--blog", "a", "b"}, errUsage},
		{"import의 도움말", []string{"import", "directus", "-h"}, flag.ErrHelp},
		{"모르는 플래그", []string{"-nope"}, errUsage},
		{"도움말", []string{"-h"}, flag.ErrHelp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := run(t.Context(), tt.args, env(nil), &stdout, &stderr); !errors.Is(err, tt.want) {
				t.Errorf("run() error = %v, want %v", err, tt.want)
			}
			if n := strings.Count(stderr.String(), usage); n != 1 {
				t.Errorf("usage printed %d times, want 1: %q", n, &stderr)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", &stdout)
			}
		})
	}
}

// healthServer는 127.0.0.1에서 GET /healthz에만 status로 답하고 포트를 돌려준다.
func healthServer(t *testing.T, status int) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestHealthcheck(t *testing.T) {
	port := healthServer(t, http.StatusOK)
	for _, host := range []string{"127.0.0.1", "", "0.0.0.0", "[::]"} {
		addr := host + ":" + port
		t.Run(addr, func(t *testing.T) {
			if err := run(t.Context(), []string{"healthcheck"}, addrEnv(addr), io.Discard, io.Discard); err != nil {
				t.Errorf("run() error = %v", err)
			}
		})
	}
}

func TestHealthcheckFails(t *testing.T) {
	unused := freeAddr(t)

	tests := []struct{ name, addr, want string }{
		{"503", ":" + healthServer(t, http.StatusServiceUnavailable), "status 503"},
		{"200이 아닌 2xx", ":" + healthServer(t, http.StatusNoContent), "status 204"},
		{"듣는 서버 없음", unused, "check health"},
		{"잘못된 설정", "localhost", "BLOGD_HTTP_ADDR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(t.Context(), []string{"healthcheck"}, addrEnv(tt.addr), io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestMissingPublicMediaURL(t *testing.T) {
	for _, value := range []string{"", "///"} {
		vars := map[string]string{"BLOGD_DATABASE_URL": "unused", "BLOGD_PUBLIC_MEDIA_URL": value}
		err := run(t.Context(), []string{"serve"}, env(vars), io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "BLOGD_PUBLIC_MEDIA_URL: required") {
			t.Errorf("media URL %q: %v", value, err)
		}
	}
}

func TestServeErrors(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"잘못된 설정", map[string]string{"BLOGD_LOG_LEVEL": "loud"}, "BLOGD_LOG_LEVEL"},
		{"DB 주소 없음", nil, "BLOGD_DATABASE_URL: required"},
		{"잘못된 DB 주소", map[string]string{
			"BLOGD_DATABASE_URL": "nope", "BLOGD_PUBLIC_MEDIA_URL": "https://media.example.com",
		}, "invalid database url"},
		{"이미 쓰는 주소", map[string]string{
			"BLOGD_HTTP_ADDR": ln.Addr().String(), "BLOGD_DATABASE_URL": downURL(t),
			"BLOGD_PUBLIC_MEDIA_URL": "https://media.example.com",
		}, "listen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 잘못 떠 버려도 테스트가 멈추지 않게 한다
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			err := run(ctx, []string{"serve"}, env(tt.vars), io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestImportRequiresConfig(t *testing.T) {
	err := run(t.Context(), []string{"import", "directus", "--blog", "sample"}, env(nil), io.Discard, io.Discard)
	if err == nil {
		t.Fatal("run() error = nil")
	}
	for _, name := range config.Import {
		if !strings.Contains(err.Error(), name+": required") {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestMigrateErrors(t *testing.T) {
	tests := []struct{ name, url, want string }{
		{"DB 주소 없음", "", "BLOGD_DATABASE_URL: required"},
		{"잘못된 DB 주소", "nope", "invalid database url"},
		{"DB가 꺼짐", downURL(t), "connect"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, action := range []string{"up", "down", "status"} {
				err := run(t.Context(), []string{"migrate", action}, env(map[string]string{"BLOGD_DATABASE_URL": tt.url}), io.Discard, io.Discard)
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("migrate %s error = %v, want it to contain %q", action, err, tt.want)
				}
				if err != nil && strings.Contains(err.Error(), "hunter2") {
					t.Errorf("migrate %s error reveals the password: %v", action, err)
				}
			}
		})
	}
}

// DB가 꺼져 있어도 띄우고, healthcheck로 확인하고, 신호 대신 ctx를 끝내 멈춘다.
func TestServeUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	vars := map[string]string{
		"BLOGD_HTTP_ADDR": freeAddr(t), "BLOGD_DATABASE_URL": downURL(t),
		"BLOGD_PUBLIC_MEDIA_URL": "https://media.example.com",
	}
	logs, stderr := io.Pipe()
	served := make(chan error, 1)
	go func() {
		err := run(ctx, []string{"serve"}, env(vars), io.Discard, stderr)
		_ = stderr.Close()
		served <- err
	}()

	// 첫 로그에서 실제 주소를 얻는다
	dec := json.NewDecoder(logs)
	var first struct{ Msg, Addr string }
	if err := dec.Decode(&first); err != nil {
		t.Fatalf("read first log: %v", err)
	}
	if first.Msg != "listening" || first.Addr == "" {
		t.Fatalf("first log = %+v, want listening with addr", first)
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		_, _ = io.Copy(io.Discard, logs)
	}()

	if err := run(ctx, []string{"healthcheck"}, addrEnv(first.Addr), io.Discard, io.Discard); err != nil {
		t.Errorf("healthcheck error = %v", err)
	}
	cancel()
	if err := <-served; err != nil {
		t.Errorf("serve error = %v, want nil", err)
	}
	<-drained
}

// freeAddr는 포트를 잡았다 놓아 지금 아무도 듣지 않는 주소를 준다.
func freeAddr(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

// 다른 곳으로 보내는 응답은 그곳이 200이어도 실패다.
func TestHealthcheckDoesNotFollowRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", http.RedirectHandler("/login", http.StatusFound))
	mux.HandleFunc("GET /login", func(http.ResponseWriter, *http.Request) {})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	err := run(t.Context(), []string{"healthcheck"}, addrEnv(srv.Listener.Addr().String()), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "status 302") {
		t.Errorf("run() error = %v", err)
	}
}

// 답하지 않는 서버를 기다리다가도 취소하면 바로 끝난다.
func TestHealthcheckCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()

	err := run(ctx, []string{"healthcheck"}, addrEnv(srv.Listener.Addr().String()), io.Discard, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("run() error = %v", err)
	}
}
