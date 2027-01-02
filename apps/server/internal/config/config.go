// Package config는 환경변수에서 설정을 읽는다.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const (
	// DatabaseURL은 PostgreSQL 접속 문자열을 담는 환경변수의 이름이다.
	DatabaseURL = "BLOGD_DATABASE_URL"

	s3Endpoint     = "BLOGD_S3_ENDPOINT"
	publicMediaURL = "BLOGD_PUBLIC_MEDIA_URL"
	directusURL    = "BLOGD_DIRECTUS_URL"
)

// Import는 가져오기에 꼭 필요한 환경변수다.
var Import = []string{
	DatabaseURL, s3Endpoint, "BLOGD_S3_BUCKET", "BLOGD_S3_ACCESS_KEY", "BLOGD_S3_SECRET_KEY", publicMediaURL, directusURL,
}

// Config는 blogd의 설정이다.
type Config struct {
	// HTTPAddr는 서버가 듣는 주소다.
	HTTPAddr    string
	LogLevel    slog.Level
	DatabaseURL Secret

	S3Endpoint, S3Region, S3Bucket string
	S3AccessKey, S3SecretKey       Secret
	// PublicMediaURL은 이미지 키 앞에 붙는 공개 주소다.
	PublicMediaURL string

	DirectusURL   string
	DirectusToken Secret
}

// logLevels는 쓸 수 있는 로그 수준이다. slog는 error+1 같은 값도 받지만 오류까지 사라질 수 있어 막는다.
var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

// LoadServe는 끝의 슬래시를 떼고도 이미지 기준 주소가 남아야 한다.
func LoadServe(getenv func(string) string) (Config, error) {
	cfg, err := Load(getenv, DatabaseURL, publicMediaURL)
	if err == nil && cfg.PublicMediaURL == "" {
		return Config{}, fmt.Errorf("load config: %s: required", publicMediaURL)
	}
	return cfg, err
}

// Load는 설정을 읽는다. required에는 명령이 꼭 써야 하는 환경변수의 이름을 준다.
// 잘못된 값과 빠진 값이 여럿이면 모두 모아서 알린다.
func Load(getenv func(string) string, required ...string) (Config, error) {
	cfg := Config{
		HTTPAddr:    ":8080",
		LogLevel:    slog.LevelInfo,
		DatabaseURL: NewSecret(getenv(DatabaseURL)),

		S3Region:      cmp.Or(getenv("BLOGD_S3_REGION"), "us-east-1"),
		S3Bucket:      getenv("BLOGD_S3_BUCKET"),
		S3AccessKey:   NewSecret(getenv("BLOGD_S3_ACCESS_KEY")),
		S3SecretKey:   NewSecret(getenv("BLOGD_S3_SECRET_KEY")),
		DirectusToken: NewSecret(getenv("BLOGD_DIRECTUS_TOKEN")),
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
	for _, field := range []struct {
		name  string
		value *string
	}{{s3Endpoint, &cfg.S3Endpoint}, {publicMediaURL, &cfg.PublicMediaURL}, {directusURL, &cfg.DirectusURL}} {
		value := strings.TrimRight(getenv(field.name), "/")
		if value == "" {
			continue
		}
		if err := checkURL(value); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", field.name, err))
		}
		*field.value = value
	}
	if u, err := url.Parse(cfg.S3Endpoint); err == nil && u.Path != "" {
		errs = append(errs, fmt.Errorf("%s: must not have a path, put the bucket in BLOGD_S3_BUCKET", s3Endpoint))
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

// checkURL은 뒤에 경로를 붙여 쓸 수 있는 주소만 받는다. 오류에 비밀번호가 찍히지 않게 값은 적지 않는다.
func checkURL(value string) error {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("must be an http or https url")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("must not have a user, query or fragment")
	}
	return nil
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
