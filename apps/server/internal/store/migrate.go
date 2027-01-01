package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/bluenyang/my-blog/apps/server/internal/dburl"
	"github.com/bluenyang/my-blog/apps/server/migrations"
)

// 다른 프로세스가 마이그레이션을 돌리고 있으면 1초마다 다시 시도하며 5분까지 기다린다.
const (
	migrateLockInterval = 1
	migrateLockRetries  = 300
)

// migrateLockTimeout은 테이블 잠금을 기다리는 시간이다. 끝나지 않은 트랜잭션 때문에 멈춰 서면
// 그 테이블을 쓰려는 다른 요청까지 뒤에서 막힌다. 실행 시간은 제한하지 않는다.
const migrateLockTimeout = "30s"

// Migration은 마이그레이션 하나와 적용된 때다. 아직 적용하지 않았으면 AppliedAt이 비어 있다.
type Migration struct {
	Name      string
	AppliedAt time.Time
}

// Migrator는 바이너리에 담긴 마이그레이션을 DB에 적용한다.
// 여러 프로세스가 함께 돌려도 advisory lock으로 한 번에 하나만 적용한다.
type Migrator struct {
	provider *goose.Provider
}

// NewMigrator는 마이그레이션을 준비한다. DB에는 아직 접속하지 않는다.
func NewMigrator(databaseURL string) (*Migrator, error) {
	cfg, err := migrationConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(migrateLockInterval, migrateLockRetries))
	if err != nil {
		return nil, fmt.Errorf("create migration lock: %w", err)
	}
	conn := stdlib.OpenDB(*cfg)
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("load migrations: %w", err), conn.Close())
	}
	return &Migrator{provider: provider}, nil
}

func migrationConfig(databaseURL string) (*pgx.ConnConfig, error) {
	cfg, err := dburl.Parse(databaseURL)
	if err != nil {
		return nil, err
	}
	params := cfg.ConnConfig.RuntimeParams
	// goose는 적용한 때를 시간대 없이 적는다
	params["timezone"] = "UTC"
	if _, ok := params["lock_timeout"]; !ok {
		params["lock_timeout"] = migrateLockTimeout
	}
	return cfg.ConnConfig, nil
}

// checkVersion은 DB가 이 바이너리보다 새로우면 거절한다.
// goose는 모르는 버전이 있어도 적용할 것이 없으면 성공으로 끝내, 배포가 된 것처럼 보인다.
func (m *Migrator) checkVersion(ctx context.Context) error {
	got, want, err := m.provider.GetVersions(ctx)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	return checkNotNewer(got, want)
}

// Close는 DB 연결을 닫는다.
func (m *Migrator) Close() error {
	if err := m.provider.Close(); err != nil {
		return fmt.Errorf("close migrator: %w", err)
	}
	return nil
}

// Up은 아직 적용하지 않은 것을 모두 적용하고 그 이름을 돌려준다.
func (m *Migrator) Up(ctx context.Context) ([]string, error) {
	if err := m.checkVersion(ctx); err != nil {
		return nil, fmt.Errorf("migrate up: %w", err)
	}
	results, err := m.provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate up: %w", err)
	}
	// 잠금을 기다리는 동안 더 새로운 바이너리가 올렸을 수 있다
	if err := m.checkVersion(ctx); err != nil {
		return nil, fmt.Errorf("migrate up: %w", err)
	}
	names := make([]string, 0, len(results))
	for _, r := range results {
		names = append(names, path.Base(r.Source.Path))
	}
	return names, nil
}

// Down은 가장 나중에 적용한 하나를 되돌리고 그 이름을 돌려준다. 되돌릴 것이 없으면 빈 문자열이다.
func (m *Migrator) Down(ctx context.Context) (string, error) {
	if err := m.checkVersion(ctx); err != nil {
		return "", fmt.Errorf("migrate down: %w", err)
	}
	result, err := m.provider.Down(ctx)
	if errors.Is(err, goose.ErrNoNextVersion) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("migrate down: %w", err)
	}
	return path.Base(result.Source.Path), nil
}

// Status는 모든 마이그레이션을 버전 순서로 돌려준다.
func (m *Migrator) Status(ctx context.Context) ([]Migration, error) {
	statuses, err := m.provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("read migration status: %w", err)
	}
	// 읽는 사이에 더 새로운 바이너리가 올렸을 수 있으므로 나중에 확인한다
	if err := m.checkVersion(ctx); err != nil {
		return nil, fmt.Errorf("read migration status: %w", err)
	}
	list := make([]Migration, 0, len(statuses))
	for _, s := range statuses {
		list = append(list, Migration{Name: path.Base(s.Source.Path), AppliedAt: s.AppliedAt})
	}
	return list, nil
}

// latestMigration은 바이너리에 담긴 가장 새로운 마이그레이션의 버전이다.
func latestMigration() (int64, error) {
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return 0, fmt.Errorf("list migrations: %w", err)
	}
	var latest int64
	for _, name := range files {
		version, err := goose.NumericComponent(name)
		if err != nil {
			return 0, fmt.Errorf("read migration version: %w", err)
		}
		latest = max(latest, version)
	}
	return latest, nil
}
