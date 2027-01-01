package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"

	_ "modernc.org/sqlite"
)

const (
	driver  = "sqlite"
	pragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, path string) (*sql.DB, error) {
	pool, err := sql.Open(driver, "file:"+(&url.URL{Path: path}).EscapedPath()+pragmas)

	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}

	if err := migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}

func migrate(ctx context.Context, pool *sql.DB) error {
	files, err := fs.Glob(migrations, "migrations/*.sql")

	if err != nil {
		return fmt.Errorf("db: migrations: %w", err)
	}

	tx, err := pool.BeginTx(ctx, nil)

	if err != nil {
		return fmt.Errorf("db: migrate: %w", err)
	}

	defer tx.Rollback()
	var applied int

	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
		return fmt.Errorf("db: version: %w", err)
	}

	if applied > len(files) {
		return fmt.Errorf("db: the data was written by a newer windgate-sync")
	}

	for _, file := range files[applied:] {
		script, err := migrations.ReadFile(file)

		if err != nil {
			return fmt.Errorf("db: migrations: %w", err)
		}

		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return fmt.Errorf("db: %s: %w", file, err)
		}
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(files))); err != nil {
		return fmt.Errorf("db: version: %w", err)
	}

	return tx.Commit()
}
