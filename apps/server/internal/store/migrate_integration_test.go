//go:build integration

package store

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3/lock"

	"github.com/bluenyang/my-blog/apps/server/internal/dbtest"
)

func migrator(t *testing.T, databaseURL string) *Migrator {
	t.Helper()
	m, err := NewMigrator(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func openPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func openStore(t *testing.T, databaseURL string) *Store {
	t.Helper()
	s, err := Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func withParam(t *testing.T, databaseURL, key, value string) string {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Set(key, value)
	u.RawQuery = query.Encode()
	return u.String()
}

// relations는 goose의 것을 뺀 public 스키마의 테이블, 색인, 시퀀스의 수다.
func relations(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	err := pool.QueryRow(t.Context(),
		`SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relname NOT LIKE 'goose_%'`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrateUpDownUp(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	m := migrator(t, databaseURL)
	pool := openPool(t, databaseURL)

	before, err := m.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 || !before[0].AppliedAt.IsZero() {
		t.Fatalf("status before up = %+v, want pending migrations", before)
	}

	applied, err := m.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(before) {
		t.Errorf("applied %v, want all of %+v", applied, before)
	}
	created := relations(t, pool)
	if created == 0 {
		t.Fatal("up created nothing")
	}
	after, err := m.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range after {
		if age := time.Since(item.AppliedAt).Abs(); age > time.Hour {
			t.Errorf("%s applied at %v, want about now", item.Name, item.AppliedAt)
		}
	}
	if again, err := m.Up(t.Context()); err != nil || len(again) != 0 {
		t.Errorf("second up = %v, %v, want nothing", again, err)
	}

	// 한 번에 하나씩, 나중 것부터 되돌린다
	for i := len(applied) - 1; i >= 0; i-- {
		if name, err := m.Down(t.Context()); err != nil || name != applied[i] {
			t.Fatalf("down = %q, %v, want %q", name, err, applied[i])
		}
	}
	if name, err := m.Down(t.Context()); err != nil || name != "" {
		t.Errorf("down on empty = %q, %v, want nothing", name, err)
	}
	if left := relations(t, pool); left != 0 {
		t.Errorf("%d relations left after down", left)
	}

	if _, err := m.Up(t.Context()); err != nil {
		t.Fatalf("up after down: %v", err)
	}
	if got := relations(t, pool); got != created {
		t.Errorf("relations after second up = %d, want %d", got, created)
	}
}

// 여러 프로세스가 함께 올려도 모두 성공하고, 한 번만 적용된다.
// 블로그가 이미 있어도 저마다 다른 content_epoch를 받는다.
func TestMigrateFillsContentEpoch(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	m := migrator(t, databaseURL)
	pool := openPool(t, databaseURL)
	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO blogs (slug, title, description, public_url, ccl_enabled, commercial_use, change_policy, content_version)
		SELECT s, s, '', 'https://example.com', false, false, 'allow', 7 FROM unnest(ARRAY['a', 'b']) AS s`); err != nil {
		t.Fatal(err)
	}
	for name := ""; name != "00002_content_epoch.sql"; {
		var err error
		if name, err = m.Down(t.Context()); err != nil || name == "" {
			t.Fatalf("down = %q, %v", name, err)
		}
	}
	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	var epochs, kept int
	if err := pool.QueryRow(t.Context(), `
		SELECT count(DISTINCT content_epoch), count(*) FILTER (WHERE content_version = 7) FROM blogs`).Scan(&epochs, &kept); err != nil {
		t.Fatal(err)
	}
	if epochs != 2 || kept != 2 {
		t.Errorf("epochs = %d, versions kept = %d, want 2 and 2", epochs, kept)
	}
}

func TestMigrateUpConcurrently(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	const n = 5
	migrators := make([]*Migrator, n)
	for i := range migrators {
		migrators[i] = migrator(t, databaseURL)
	}

	results := make([][]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, m := range migrators {
		wg.Go(func() {
			<-start
			results[i], errs[i] = m.Up(t.Context())
		})
	}
	close(start)
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, r := range results {
		total += len(r)
	}
	status, err := migrators[0].Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if total != len(status) {
		t.Errorf("applied %d times in total, want %d: %v", total, len(status), results)
	}
}

// 다른 프로세스가 마이그레이션 잠금을 쥐고 있으면 기다리고, 놓으면 이어서 적용한다.
func TestMigrateWaitsForLock(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	m := migrator(t, databaseURL)
	// goose와 같은 잠금을 다른 연결에서 쥔다
	conn, err := pgx.Connect(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(t.Context())) }()
	if _, err := conn.Exec(t.Context(), "SELECT pg_advisory_lock($1)", lock.DefaultLockID); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if applied, err := m.Up(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("up while locked = %v, %v, want it to wait until the deadline", applied, err)
	}
	if n := relations(t, openPool(t, databaseURL)); n != 0 {
		t.Errorf("%d relations created while locked", n)
	}

	if _, err := conn.Exec(t.Context(), "SELECT pg_advisory_unlock($1)", lock.DefaultLockID); err != nil {
		t.Fatal(err)
	}
	if applied, err := m.Up(t.Context()); err != nil || len(applied) == 0 {
		t.Errorf("up after unlock = %v, %v", applied, err)
	}
}

// 끝나지 않은 트랜잭션이 테이블을 쥐고 있으면 무한정 기다리지 않고 실패하며, 다시 돌리면 된다.
func TestMigrateTableLockTimeout(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	if _, err := migrator(t, databaseURL).Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool := openPool(t, databaseURL)
	created := relations(t, pool)
	blocker, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := blocker.Exec(t.Context(), "SELECT FROM posts JOIN blogs ON blogs.id = posts.blog_id"); err != nil {
		t.Fatal(err)
	}

	m := migrator(t, withParam(t, databaseURL, "lock_timeout", "200ms"))
	// 제한이 듣지 않아도 테스트가 멈추지 않게 한다
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	_, err = m.Down(ctx)
	const lockNotAvailable = "55P03"
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != lockNotAvailable {
		t.Fatalf("down while a table is locked = %v, want SQLSTATE %s", err, lockNotAvailable)
	}
	if got := relations(t, pool); got != created {
		t.Errorf("relations after failed down = %d, want %d", got, created)
	}
	// 실패해도 잠금을 놓아야 다음 실행이 기다리지 않는다
	var held int
	err = pool.QueryRow(t.Context(), `
		SELECT count(*) FROM pg_locks
		WHERE locktype = 'advisory' AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&held)
	if err != nil || held != 0 {
		t.Errorf("advisory locks held after failure = %d, %v", held, err)
	}

	if err := blocker.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if name, err := m.Down(ctx); err != nil || name == "" {
		t.Errorf("down after the blocker ended = %q, %v", name, err)
	}
}

// 이전 바이너리는 더 새로운 스키마를 최신이라고 하지도, 되돌리지도 않는다.
func TestMigrateRefusesNewerSchema(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	m := migrator(t, databaseURL)
	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool := openPool(t, databaseURL)
	created := relations(t, pool)
	if _, err := pool.Exec(t.Context(),
		"INSERT INTO goose_db_version (version_id, is_applied) SELECT max(version_id) + 1, true FROM goose_db_version"); err != nil {
		t.Fatal(err)
	}

	_, upErr := m.Up(t.Context())
	_, statusErr := m.Status(t.Context())
	_, downErr := m.Down(t.Context())
	for name, err := range map[string]error{
		"up": upErr, "status": statusErr, "down": downErr, "ready": openStore(t, databaseURL).Ready(t.Context()),
	} {
		if !errors.Is(err, ErrSchemaNewer) {
			t.Errorf("%s error = %v, want ErrSchemaNewer", name, err)
		}
	}
	if got := relations(t, pool); got != created {
		t.Errorf("relations = %d, want %d", got, created)
	}
}

func TestReady(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	s := openStore(t, databaseURL)
	m := migrator(t, databaseURL)

	wantNotReady := func(reason string) {
		t.Helper()
		if err := s.Ready(t.Context()); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("Ready() error = %v, want it to contain %q", err, reason)
		}
	}
	wantNotReady("not migrated")
	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Ready(t.Context()); err != nil {
		t.Errorf("Ready() error = %v", err)
	}
	if _, err := m.Down(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantNotReady("schema version is")
}

// 특수문자가 든 비밀번호로 인증에 실패해도, 인코딩한 것과 원래 것 모두 오류에 나오지 않는다.
func TestRejectedPasswordIsHidden(t *testing.T) {
	t.Parallel()
	u, err := url.Parse(dbtest.New(t))
	if err != nil {
		t.Fatal(err)
	}
	const password = "hunter2@/?#:%tail"
	u.User = url.UserPassword(u.User.Username(), password)

	_, upErr := migrator(t, u.String()).Up(t.Context())
	for name, err := range map[string]error{"ready": openStore(t, u.String()).Ready(t.Context()), "up": upErr} {
		const invalidPassword = "28P01"
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != invalidPassword {
			t.Errorf("%s error = %v, want SQLSTATE %s", name, err, invalidPassword)
			continue
		}
		for _, part := range []string{"hunter2", "tail", u.User.String()} {
			if strings.Contains(err.Error(), part) {
				t.Errorf("%s error reveals %q: %v", name, part, err)
			}
		}
	}
}

func TestInTx(t *testing.T) {
	t.Parallel()
	databaseURL := dbtest.New(t)
	if _, err := migrator(t, databaseURL).Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := openStore(t, databaseURL)
	insert := func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "INSERT INTO users (nickname) VALUES ('a')")
		return err
	}
	count := func() (n int) {
		t.Helper()
		if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM users").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	failure := errors.New("stop")
	err := s.InTx(t.Context(), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return errors.Join(insert(tx), failure)
	})
	if !errors.Is(err, failure) || count() != 0 {
		t.Errorf("failed tx: error = %v, users = %d, want rollback", err, count())
	}
	if err := s.InTx(t.Context(), pgx.TxOptions{}, insert); err != nil || count() != 1 {
		t.Errorf("tx: error = %v, users = %d, want commit", err, count())
	}
	if err := s.InTx(t.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly}, insert); err == nil {
		t.Error("write in a read only tx succeeded")
	}
}
