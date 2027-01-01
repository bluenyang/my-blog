package dburl

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseDefaults(t *testing.T) {
	cfg, err := Parse("postgres://blogd:pw@localhost/blogd")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxConns != maxConns || cfg.ConnConfig.ConnectTimeout != connectTimeout {
		t.Errorf("max conns = %d, connect timeout = %v", cfg.MaxConns, cfg.ConnConfig.ConnectTimeout)
	}

	cfg, err = Parse("postgres://blogd:pw@localhost/blogd?pool_max_conns=3&connect_timeout=1&application_name=x")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxConns != 3 || cfg.ConnConfig.ConnectTimeout != time.Second || cfg.ConnConfig.RuntimeParams["application_name"] != "x" {
		t.Errorf("url settings were overridden: %d, %v, %v", cfg.MaxConns, cfg.ConnConfig.ConnectTimeout, cfg.ConnConfig.RuntimeParams)
	}
}

func TestParseEncodedPassword(t *testing.T) {
	cfg, err := Parse("postgres://blogd:a%40b%2Fc%3Fd%23e%25f@localhost/blogd")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.ConnConfig.Password, "a@b/c?d#e%f"; got != want {
		t.Errorf("password = %q, want %q", got, want)
	}
}

// 잘못된 접속 문자열은 어떤 모양이든 비밀번호를 드러내지 않는다.
func TestInvalidHidesPassword(t *testing.T) {
	for _, raw := range []string{
		"",
		"hunter2",
		"mysql://blogd:hunter2@localhost/blogd",
		"host=localhost password=hunter2",
		"postgres://blogd:hunter2@localhost:port/blogd",             // trufflehog:ignore
		"postgres://blogd:hunter2@localhost/blogd?sslmode=nope",     // trufflehog:ignore
		"postgres://blogd:hunter2@localhost/blogd?pool_max_conns=0", // trufflehog:ignore
		"postgres://blogd:hunter2%zz@localhost/blogd",               // trufflehog:ignore
		"postgres://blogd:hunter2/x@localhost/blogd",                // trufflehog:ignore
		"postgres://blogd:12/hunter2@localhost/blogd",               // trufflehog:ignore
		"postgres://blogd:12?hunter2@localhost/blogd",               // trufflehog:ignore
		"postgres://blogd:12#hunter2@localhost/blogd",               // trufflehog:ignore
		"postgres://blogd:x@hunter2/y@localhost/blogd",              // trufflehog:ignore
	} {
		_, err := Parse(raw)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: error = %v, want ErrInvalid", raw, err)
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: error reveals the password: %v", raw, err)
		}
	}
}
