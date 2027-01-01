//go:build integration

package dbtest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// 테스트마다 다른 DB를 받고, 그 DB는 비어 있다.
func TestNew(t *testing.T) {
	first, second := New(t), New(t)
	if first == second {
		t.Fatal("two tests share a database")
	}
	onDatabase(t, first, func(ctx context.Context, conn *pgx.Conn) error {
		var tables int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tables); err != nil {
			return err
		}
		if tables != 0 {
			t.Errorf("new database has %d tables", tables)
		}
		return nil
	})
}
