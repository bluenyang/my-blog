package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/config"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
)

func migrate(
	ctx context.Context, getenv func(string) string, stdout io.Writer,
	action func(context.Context, *store.Migrator, io.Writer) error,
) (err error) {
	cfg, err := config.Load(getenv, config.DatabaseURL)
	if err != nil {
		return err
	}
	m, err := store.NewMigrator(cfg.DatabaseURL.Reveal())
	if err != nil {
		return fmt.Errorf("open migrator: %w", err)
	}
	defer func() { err = errors.Join(err, m.Close()) }()
	return action(ctx, m, stdout)
}

func migrateUp(ctx context.Context, m *store.Migrator, stdout io.Writer) error {
	applied, err := m.Up(ctx)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		_, err := fmt.Fprintln(stdout, "already up to date")
		return err
	}
	for _, name := range applied {
		if _, err := fmt.Fprintln(stdout, "applied", name); err != nil {
			return err
		}
	}
	return nil
}

func migrateDown(ctx context.Context, m *store.Migrator, stdout io.Writer) error {
	reverted, err := m.Down(ctx)
	if err != nil {
		return err
	}
	if reverted == "" {
		_, err := fmt.Fprintln(stdout, "nothing to revert")
		return err
	}
	_, err = fmt.Fprintln(stdout, "reverted", reverted)
	return err
}

func migrateStatus(ctx context.Context, m *store.Migrator, stdout io.Writer) error {
	list, err := m.Status(ctx)
	if err != nil {
		return err
	}
	for _, item := range list {
		state := "pending"
		if !item.AppliedAt.IsZero() {
			state = item.AppliedAt.UTC().Format(time.RFC3339)
		}
		if _, err := fmt.Fprintf(stdout, "%-20s  %s\n", state, item.Name); err != nil {
			return err
		}
	}
	return nil
}
