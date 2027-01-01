package store

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/bluenyang/my-blog/apps/server/internal/dburl"
)

func TestMigrationLockTimeout(t *testing.T) {
	for raw, want := range map[string]string{
		"postgres://localhost/blogd":                  migrateLockTimeout,
		"postgres://localhost/blogd?lock_timeout=1ms": "1ms",
	} {
		cfg, err := migrationConfig(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.RuntimeParams["lock_timeout"]; got != want {
			t.Errorf("%s: lock_timeout = %q, want %q", raw, got, want)
		}
		if got, ok := cfg.RuntimeParams["statement_timeout"]; ok {
			t.Errorf("%s: statement_timeout = %q, want none", raw, got)
		}
	}
}

func TestInvalidURL(t *testing.T) {
	_, openErr := Open(t.Context(), "nope")
	_, migrateErr := NewMigrator("nope")
	for _, err := range []error{openErr, migrateErr} {
		if !errors.Is(err, dburl.ErrInvalid) {
			t.Errorf("error = %v, want dburl.ErrInvalid", err)
		}
	}
}

// DB가 꺼져 있어도 열리고, 준비되지 않은 이유에 비밀번호가 없다.
func TestUnreachable(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	s, err := Open(t.Context(), "postgres://blogd:hunter2@"+addr+"/blogd?sslmode=disable") // trufflehog:ignore
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer s.Close()
	if err := s.Ready(t.Context()); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("Ready() error = %v", err)
	}
}

func TestLatestMigration(t *testing.T) {
	got, err := latestMigration()
	if err != nil || got < 1 {
		t.Errorf("latestMigration() = %d, %v", got, err)
	}
}
