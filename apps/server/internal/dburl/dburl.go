// Package dburl은 PostgreSQL 접속 문자열을 읽는다. 잘못된 문자열의 오류에 비밀번호가 섞이지 않게 한다.
package dburl

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// maxConns는 한 프로세스가 쓰는 연결 수다. 홈랩의 Postgres를 다른 서비스와 나눠 쓴다.
	maxConns = 10
	// connectTimeout은 답하지 않는 DB를 기다리는 시간이다. pgx의 기본값은 2분이다.
	connectTimeout = 5 * time.Second
)

// ErrInvalid는 접속 문자열이 잘못됐다는 뜻이다.
// pgx의 오류는 비밀번호를 다 가리지 못할 때가 있어 원래 오류를 담지 않는다.
var ErrInvalid = errors.New("invalid database url: want postgres://user:password@host:port/database with special characters percent-encoded")

// Parse는 접속 문자열을 읽고, 직접 적지 않은 값에 blogd의 기본값을 채운다.
func Parse(databaseURL string) (*pgxpool.Config, error) {
	u, err := url.Parse(databaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, ErrInvalid
	}
	// 비밀번호에 /, ?, #, @이 그대로 있으면 일부가 호스트로 읽혀 접속 오류에 찍힐 수 있다
	if n := strings.Count(databaseURL, "@"); n > 1 || (n == 1 && u.User == nil) {
		return nil, ErrInvalid
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, ErrInvalid
	}
	query := u.Query()
	if !query.Has("pool_max_conns") {
		cfg.MaxConns = maxConns
	}
	if !query.Has("connect_timeout") {
		cfg.ConnConfig.ConnectTimeout = connectTimeout
	}
	if !query.Has("application_name") {
		cfg.ConnConfig.RuntimeParams["application_name"] = "blogd"
	}
	return cfg, nil
}
