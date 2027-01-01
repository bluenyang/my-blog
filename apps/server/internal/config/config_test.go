package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want Config
	}{
		{"기본값", nil, Config{HTTPAddr: ":8080", LogLevel: slog.LevelInfo}},
		{"빈 값은 기본값", map[string]string{"BLOGD_HTTP_ADDR": "", "BLOGD_LOG_LEVEL": ""}, Config{HTTPAddr: ":8080", LogLevel: slog.LevelInfo}},
		{"포트만", map[string]string{"BLOGD_HTTP_ADDR": ":9000"}, Config{HTTPAddr: ":9000", LogLevel: slog.LevelInfo}},
		{"IPv4 주소", map[string]string{"BLOGD_HTTP_ADDR": "127.0.0.1:9000"}, Config{HTTPAddr: "127.0.0.1:9000", LogLevel: slog.LevelInfo}},
		{"IPv6 주소", map[string]string{"BLOGD_HTTP_ADDR": "[::1]:9000"}, Config{HTTPAddr: "[::1]:9000", LogLevel: slog.LevelInfo}},
		{"debug", map[string]string{"BLOGD_LOG_LEVEL": "debug"}, Config{HTTPAddr: ":8080", LogLevel: slog.LevelDebug}},
		{"info", map[string]string{"BLOGD_LOG_LEVEL": "info"}, Config{HTTPAddr: ":8080", LogLevel: slog.LevelInfo}},
		{"대문자 WARN", map[string]string{"BLOGD_LOG_LEVEL": "WARN"}, Config{HTTPAddr: ":8080", LogLevel: slog.LevelWarn}},
		{"error", map[string]string{"BLOGD_LOG_LEVEL": "error"}, Config{HTTPAddr: ":8080", LogLevel: slog.LevelError}},
		{"둘 다", map[string]string{"BLOGD_HTTP_ADDR": ":1", "BLOGD_LOG_LEVEL": "error"}, Config{HTTPAddr: ":1", LogLevel: slog.LevelError}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(env(tt.vars))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadInvalid(t *testing.T) {
	const addr, level = "BLOGD_HTTP_ADDR", "BLOGD_LOG_LEVEL"
	tests := []struct {
		name string
		vars map[string]string
		want []string // 오류에 이름이 나와야 하는 변수
	}{
		{"포트 없음", map[string]string{addr: "localhost"}, []string{addr}},
		{"괄호 없는 IPv6", map[string]string{addr: "::1:8080"}, []string{addr}},
		{"모르는 로그 수준", map[string]string{level: "loud"}, []string{level}},
		{"둘 다 잘못됨", map[string]string{addr: "localhost", level: "loud"}, []string{addr, level}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(env(tt.vars))
			if err == nil {
				t.Fatalf("Load() = %+v, want error", got)
			}
			if got != (Config{}) {
				t.Errorf("Load() = %+v, want zero config", got)
			}
			for _, key := range []string{addr, level} {
				want := false
				for _, w := range tt.want {
					want = want || w == key
				}
				if strings.Contains(err.Error(), key) != want {
					t.Errorf("error %q mentions %s = %v, want %v", err, key, !want, want)
				}
			}
		})
	}
}

func TestLoadRejectsPort(t *testing.T) {
	t.Parallel()

	for _, addr := range []string{"127.0.0.1:", "127.0.0.1:99999", ":http", ":-1", ":0", ":0000", "user@127.0.0.1:8080", "[fe80::1%eth0]:8080", "example.com:8080"} {
		_, err := Load(func(key string) string {
			if key == "BLOGD_HTTP_ADDR" {
				return addr
			}
			return ""
		})
		if err == nil || !strings.Contains(err.Error(), "BLOGD_HTTP_ADDR") {
			t.Errorf("Load(%q) error = %v", addr, err)
		}
	}
}

func TestLoadRejectsLogLevel(t *testing.T) {
	t.Parallel()

	for _, level := range []string{"error+1", "info-4", "trace"} {
		_, err := Load(func(key string) string {
			if key == "BLOGD_LOG_LEVEL" {
				return level
			}
			return ""
		})
		if err == nil || !strings.Contains(err.Error(), "BLOGD_LOG_LEVEL") {
			t.Errorf("Load(%q) error = %v", level, err)
		}
	}
}
