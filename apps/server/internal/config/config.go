// Package config는 환경변수에서 설정을 읽는다.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// DatabaseURL은 PostgreSQL 접속 문자열을 담는 환경변수의 이름이다.
const DatabaseURL = "BLOGD_DATABASE_URL"

// Config는 blogd의 설정이다.
type Config struct {
	// HTTPAddr는 서버가 듣는 주소다.
	HTTPAddr    string
	LogLevel    slog.Level
	DatabaseURL Secret
}

// logLevels는 쓸 수 있는 로그 수준이다. slog는 error+1 같은 값도 받지만 오류까지 사라질 수 있어 막는다.
var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

// Load는 설정을 읽는다. required에는 명령이 꼭 써야 하는 환경변수의 이름을 준다.
// 잘못된 값과 빠진 값이 여럿이면 모두 모아서 알린다.
func Load(getenv func(string) string, required ...string) (Config, error) {
	cfg := Config{
		HTTPAddr:    ":8080",
		LogLevel:    slog.LevelInfo,
		DatabaseURL: NewSecret(getenv(DatabaseURL)),
	}
	var errs []error

	if addr := getenv("BLOGD_HTTP_ADDR"); addr != "" {
		if err := checkAddr(addr); err != nil {
			errs = append(errs, fmt.Errorf("BLOGD_HTTP_ADDR: %w", err))
		}
		cfg.HTTPAddr = addr
	}
	if level := getenv("BLOGD_LOG_LEVEL"); level != "" {
		parsed, ok := logLevels[strings.ToLower(level)]
		if !ok {
			errs = append(errs, fmt.Errorf("BLOGD_LOG_LEVEL: unknown level %q", level))
		}
		cfg.LogLevel = parsed
	}
	for _, name := range required {
		if getenv(name) == "" {
			errs = append(errs, fmt.Errorf("%s: required", name))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	return cfg, nil
}

func checkAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	// healthcheck가 같은 주소로 묻기 때문에 URL에 그대로 쓸 수 있는 것만 받는다
	if ip, err := netip.ParseAddr(host); host != "" && host != "localhost" && (err != nil || ip.Zone() != "") {
		return fmt.Errorf("invalid host %q: use an IP address or localhost", host)
	}
	// 비우거나 0이면 아무 포트에서나 듣게 되어 healthcheck가 찾을 수 없다
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return fmt.Errorf("invalid port %q", port)
	}
	return nil
}
