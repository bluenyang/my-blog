package dbtest

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestWithDatabase(t *testing.T) {
	for _, admin := range []string{
		"postgres://u:pw@localhost:5432/blogd?sslmode=disable", // trufflehog:ignore
		"postgres://u:pw@localhost:5432",                       // trufflehog:ignore
		"postgres://u:pw@localhost:5432/a%2Fb",                 // trufflehog:ignore
		"postgresql:///blogd?host=/tmp&user=u",
	} {
		got, err := withDatabase(admin, "temp")
		if err != nil {
			t.Errorf("%q: %v", admin, err)
			continue
		}
		cfg, err := pgx.ParseConfig(got)
		if err != nil || cfg.Database != "temp" || cfg.User != "u" {
			t.Errorf("%q became %q: %v", admin, got, err)
		}
	}
}

// 쓰던 DB에 접속하게 되는 문자열은 거절하고, 이유에 비밀번호를 담지 않는다.
func TestWithDatabaseRejects(t *testing.T) {
	for _, admin := range []string{
		"postgres://u:hunter2@localhost/postgres?dbname=blogd",                   // trufflehog:ignore
		"postgres://u:hunter2@localhost/postgres?database=blogd",                 // trufflehog:ignore
		"postgres://u:hunter2@localhost/postgres?sslmode=disable&%64bname=blogd", // trufflehog:ignore
		"postgres://u:hunter2@localhost/postgres?dbname=",                        // trufflehog:ignore
		"postgres://u:12/hunter2@localhost/blogd",                                // trufflehog:ignore
		"postgres://u:hunter2%zz@localhost/blogd",                                // trufflehog:ignore
		"host=localhost password=hunter2 dbname=blogd",
	} {
		got, err := withDatabase(admin, "temp")
		if err == nil {
			t.Errorf("%q was accepted as %q", admin, got)
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: error reveals the password: %v", admin, err)
		}
	}
}
