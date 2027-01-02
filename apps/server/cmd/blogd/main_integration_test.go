//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/dbtest"
)

// startServe는 serve를 띄우고 주소와, 멈춘 뒤 모든 로그를 돌려주는 함수를 준다.
func startServe(t *testing.T, databaseURL string) (addr string, stop func() string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	vars := map[string]string{
		"BLOGD_HTTP_ADDR": freeAddr(t), "BLOGD_DATABASE_URL": databaseURL, "BLOGD_LOG_LEVEL": "debug",
		"BLOGD_PUBLIC_MEDIA_URL": "https://media.example.com",
	}
	reader, stderr := io.Pipe()
	served := make(chan error, 1)
	go func() {
		err := run(ctx, []string{"serve"}, env(vars), io.Discard, stderr)
		_ = stderr.Close()
		served <- err
	}()

	var logs bytes.Buffer
	dec := json.NewDecoder(io.TeeReader(reader, &logs))
	var first struct{ Addr string }
	if err := dec.Decode(&first); err != nil {
		cancel()
		t.Fatalf("read first log: %v (serve: %v)", err, <-served)
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		_, _ = io.Copy(&logs, reader)
	}()
	return first.Addr, func() string {
		cancel()
		if err := <-served; err != nil {
			t.Errorf("serve error = %v", err)
		}
		<-drained
		return logs.String()
	}
}

func getReady(t *testing.T, addr string) (status int, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/readyz", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b)
}

func migrateOutput(t *testing.T, databaseURL, action string) string {
	t.Helper()
	var stdout bytes.Buffer
	if err := run(t.Context(), []string{"migrate", action}, env(map[string]string{"BLOGD_DATABASE_URL": databaseURL}), &stdout, io.Discard); err != nil {
		t.Fatalf("migrate %s: %v", action, err)
	}
	return stdout.String()
}

// 뜰 때 스키마를 바꾸지 않고, migrate를 돌리면 다시 띄우지 않아도 준비된다.
func TestReadyzFollowsMigrations(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	addr, stop := startServe(t, databaseURL)

	if status, body := getReady(t, addr); status != http.StatusServiceUnavailable || body != "not ready\n" {
		t.Errorf("before migrate: %d %q", status, body)
	}
	if out := migrateOutput(t, databaseURL, "status"); !strings.Contains(out, "pending") {
		t.Errorf("status before up = %q", out)
	}
	if out := migrateOutput(t, databaseURL, "up"); !strings.Contains(out, "applied 00001_content_schema.sql") {
		t.Errorf("up = %q", out)
	}
	if out := migrateOutput(t, databaseURL, "up"); out != "already up to date\n" {
		t.Errorf("second up = %q", out)
	}
	if status, body := getReady(t, addr); status != http.StatusOK || body != "ok\n" {
		t.Errorf("after migrate: %d %q", status, body)
	}
	if out := migrateOutput(t, databaseURL, "status"); strings.Contains(out, "pending") {
		t.Errorf("status after up = %q", out)
	}
	if out := migrateOutput(t, databaseURL, "down"); !strings.Contains(out, "reverted ") {
		t.Errorf("down = %q", out)
	}

	logs := stop()
	if !strings.Contains(logs, "not migrated") {
		t.Errorf("logs do not explain why it was not ready: %s", logs)
	}
	assertNoPassword(t, logs, databaseURL)
}

func TestReadyzUnreachable(t *testing.T) {
	t.Parallel()
	databaseURL := downURL(t)
	addr, stop := startServe(t, databaseURL)
	if status, body := getReady(t, addr); status != http.StatusServiceUnavailable || body != "not ready\n" {
		t.Errorf("response = %d %q", status, body)
	}
	logs := stop()
	if !strings.Contains(logs, "failed to connect") {
		t.Errorf("logs do not explain why it was not ready: %s", logs)
	}
	assertNoPassword(t, logs, databaseURL)
}

// 연결은 받지만 답하지 않는 DB를 기다리다 오케스트레이터의 확인까지 멈추지 않는다.
func TestReadyzSilentDatabase(t *testing.T) {
	t.Parallel()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan struct{}, 1)
	var conns sync.WaitGroup
	conns.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case accepted <- struct{}{}:
			default:
			}
			// 상대가 끊을 때까지 읽기만 한다
			conns.Go(func() {
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
			})
		}
	})
	defer conns.Wait()
	defer func() { _ = ln.Close() }()

	databaseURL := "postgres://blogd:hunter2@" + ln.Addr().String() + "/blogd?sslmode=disable" // trufflehog:ignore
	addr, stop := startServe(t, databaseURL)
	start := time.Now()
	status, body := getReady(t, addr)
	// api의 기한은 2초다. DB 접속 기한(5초)이 아니라 이것으로 끝나야 한다
	if took := time.Since(start); took < time.Second || took > 4*time.Second {
		t.Errorf("answered after %v, want about 2s", took)
	}
	if status != http.StatusServiceUnavailable || body != "not ready\n" {
		t.Errorf("response = %d %q", status, body)
	}
	select {
	case <-accepted:
	default:
		t.Error("the database was never dialed")
	}
	assertNoPassword(t, stop(), databaseURL)
}

// assertNoPassword는 접속 문자열과 비밀번호가 로그에 없는지 본다.
// 개발용 DB는 사용자 이름과 비밀번호가 같으므로 "사용자:비밀번호"로 찾는다.
func assertNoPassword(t *testing.T, logs, databaseURL string) {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{databaseURL, u.User.String(), "hunter2"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs reveal the password: %s", logs)
		}
	}
}
