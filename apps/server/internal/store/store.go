// Package store는 PostgreSQL에 콘텐츠를 저장하고 읽는다.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bluenyang/my-blog/apps/server/internal/dburl"
	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// sessionLimits는 잘못된 쿼리나 끝내지 않은 트랜잭션이 연결과 잠금을 오래 쥐지 못하게 한다.
// 마이그레이션은 오래 걸릴 수 있어 적용하지 않고 migrateLockTimeout만 쓴다.
var sessionLimits = map[string]string{
	"statement_timeout":                   "30s",
	"lock_timeout":                        "10s",
	"idle_in_transaction_session_timeout": "60s",
}

// undefinedTable은 테이블이 없다는 SQLSTATE다.
const undefinedTable = "42P01"

// ErrSchemaNewer는 DB의 스키마를 이 바이너리보다 새로운 것이 만들었다는 뜻이다.
var ErrSchemaNewer = errors.New("schema is newer than this binary")

// Store는 DB 연결 묶음이다.
type Store struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	// schemaVersion은 이 바이너리가 아는 가장 새로운 마이그레이션이다.
	schemaVersion int64
}

// Open은 연결을 준비한다. DB에 바로 접속하지 않으므로 DB가 꺼져 있어도 성공한다. 연결되는지는 Ready로 안다.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := dburl.Parse(databaseURL)
	if err != nil {
		return nil, err
	}
	// 접속 문자열에 직접 적은 값이 있으면 그것을 따른다
	for name, value := range sessionLimits {
		if _, ok := cfg.ConnConfig.RuntimeParams[name]; !ok {
			cfg.ConnConfig.RuntimeParams[name] = value
		}
	}
	version, err := latestMigration()
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	return &Store{pool: pool, queries: db.New(pool), schemaVersion: version}, nil
}

// Close는 쓰고 있는 연결이 돌아오기를 기다려 모두 닫는다.
func (s *Store) Close() { s.pool.Close() }

// Ready는 DB가 답하고 스키마가 이 바이너리와 맞는지 확인한다.
func (s *Store) Ready(ctx context.Context) error {
	got, err := s.queries.SchemaVersion(ctx)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == undefinedTable {
		return errors.New("schema is not migrated")
	}
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if err := checkNotNewer(got, s.schemaVersion); err != nil {
		return err
	}
	if got < s.schemaVersion {
		return fmt.Errorf("schema version is %d, want %d", got, s.schemaVersion)
	}
	return nil
}

// checkNotNewer는 readyz와 migrate가 같은 기준으로 판단하게 한다.
func checkNotNewer(got, want int64) error {
	if got > want {
		return fmt.Errorf("%w: schema version is %d, want %d", ErrSchemaNewer, got, want)
	}
	return nil
}

// InTx는 fn을 트랜잭션 하나에서 실행한다. fn이 오류를 돌려주면 모두 되돌린다.
func (s *Store) InTx(ctx context.Context, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	if err := pgx.BeginTxFunc(ctx, s.pool, opts, fn); err != nil {
		return fmt.Errorf("transaction: %w", err)
	}
	return nil
}
