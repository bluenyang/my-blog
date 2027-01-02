package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// unlockTimeout은 잠금이 풀리기를 기다리는 한도다.
const unlockTimeout = 5 * time.Second

// ErrImportRunning은 다른 가져오기가 아직 끝나지 않았다는 뜻이다.
var ErrImportRunning = errors.New("another import is running")

// ImportSession은 가져오기 하나가 처음부터 끝까지 쓰는 연결이다. 열려 있는 동안 다른 가져오기는 시작하지 못한다.
// 잠금을 쥔 연결로 쓰므로, 연결이 끊겨 잠금이 풀렸으면 쓰기도 실패한다.
type ImportSession struct{ conn *pgxpool.Conn }

// BeginImport는 가져오기의 차례를 잡는다. 이미 도는 것이 있으면 기다리지 않고 ErrImportRunning을 준다.
func (s *Store) BeginImport(ctx context.Context) (*ImportSession, error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	session := &ImportSession{conn: conn}
	locked, err := db.New(conn).TryLockImports(ctx)
	if err != nil {
		// 답을 못 받았어도 잠금은 잡혔을 수 있다
		session.Close(ctx)
		return nil, fmt.Errorf("lock imports: %w", err)
	}
	if !locked {
		conn.Release()
		return nil, ErrImportRunning
	}
	return session, nil
}

// InTx는 fn을 트랜잭션 하나에서 실행한다. fn이 오류를 돌려주면 모두 되돌린다.
func (i *ImportSession) InTx(ctx context.Context, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	if err := pgx.BeginTxFunc(ctx, i.conn, opts, fn); err != nil {
		return fmt.Errorf("transaction: %w", err)
	}
	return nil
}

// Close는 잠금을 푼다. ctx가 이미 취소됐어도 푼다. 풀지 못하면 연결을 닫아 서버가 풀게 한다.
func (i *ImportSession) Close(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
	defer cancel()
	if err := db.New(i.conn).UnlockImports(ctx); err == nil {
		i.conn.Release()
		return
	}
	conn := i.conn.Hijack()
	_ = conn.Close(ctx)
	select {
	case <-conn.PgConn().CleanupDone():
	case <-ctx.Done():
	}
}
