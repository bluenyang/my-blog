// Package dbtest는 통합 테스트가 쓸 임시 DB를 만든다.
package dbtest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bluenyang/my-blog/apps/server/internal/dburl"
)

// envURL은 임시 DB를 만들 권한이 있는 접속 문자열을 담는 환경변수의 이름이다.
const envURL = "BLOGD_TEST_DATABASE_URL"

// New는 빈 DB를 만들고 접속 문자열을 돌려준다. 테스트가 끝나면 지운다.
// 테스트마다 DB가 따로라서 패키지와 테스트를 나란히 돌려도 서로 섞이지 않는다.
func New(t testing.TB) string {
	t.Helper()
	admin := os.Getenv(envURL)
	if admin == "" {
		// CI에서 건너뛰면 아무것도 확인하지 않고 통과한다
		if os.Getenv("CI") == "true" {
			t.Fatalf("%s is required in CI", envURL)
		}
		t.Skipf("%s is not set. see apps/server/README.md", envURL)
	}
	name := "blogd_test_" + strings.ToLower(rand.Text())
	temp, err := withDatabase(admin, name)
	if err != nil {
		t.Fatalf("%s: %v", envURL, err)
	}

	// DB 이름은 바인딩할 수 없어 pgx로 감싸 넣는다. 이름은 위에서 만든 것뿐이다
	ident := pgx.Identifier{name}.Sanitize()
	// template1에 누가 접속해 있으면 만들 수 없어 template0에서 만든다
	onDatabase(t, admin, func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "CREATE DATABASE "+ident+" TEMPLATE template0")
		return err
	})
	t.Cleanup(func() {
		onDatabase(t, admin, func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "DROP DATABASE "+ident+" WITH (FORCE)")
			return err
		})
	})

	// 테스트는 테이블을 지우기도 하므로 정말 임시 DB에 접속되는지 확인하고 내준다
	onDatabase(t, temp, func(ctx context.Context, conn *pgx.Conn) error {
		var current string
		if err := conn.QueryRow(ctx, "SELECT current_database()").Scan(&current); err != nil {
			return err
		}
		if current != name {
			return fmt.Errorf("connected to %q, want %q", current, name)
		}
		return nil
	})
	return temp
}

// withDatabase는 접속할 DB만 name으로 바꾼다. 다른 DB에 접속하게 되는 문자열은 거절한다.
func withDatabase(admin, name string) (string, error) {
	if _, err := dburl.Parse(admin); err != nil {
		return "", err
	}
	u, err := url.Parse(admin)
	if err != nil {
		return "", dburl.ErrInvalid
	}
	// pgx는 경로보다 이 값을 먼저 쓴다. 그대로 두면 테스트가 쓰던 DB의 테이블을 지운다
	for _, key := range []string{"dbname", "database"} {
		if u.Query().Has(key) {
			return "", fmt.Errorf("query parameter %q is not allowed: put the database in the path", key)
		}
	}
	u.Path, u.RawPath = "/"+name, ""
	cfg, err := dburl.Parse(u.String())
	if err != nil {
		return "", err
	}
	if cfg.ConnConfig.Database != name {
		return "", errors.New("url does not lead to the temporary database")
	}
	return u.String(), nil
}

func onDatabase(t testing.TB, databaseURL string, fn func(context.Context, *pgx.Conn) error) {
	t.Helper()
	cfg, err := dburl.Parse(databaseURL)
	if err != nil {
		t.Fatalf("%s: %v", envURL, err)
	}
	// Cleanup에서는 t.Context()가 이미 끝나 있다
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg.ConnConfig)
	if err != nil {
		t.Fatalf("connect to %s: %v", envURL, err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if err := fn(ctx, conn); err != nil {
		t.Fatalf("prepare test database: %v", err)
	}
}
