// Package db opens Postgres and checks goose migrations.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Connect opens a pgx pool for databaseURL.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

// MigrationsDir returns DONNA_MIGRATIONS_DIR, or database/migrations found by walking up from the working directory.
func MigrationsDir() (string, error) {
	if dir := os.Getenv("DONNA_MIGRATIONS_DIR"); dir != "" {
		return dir, nil
	}

	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}

	dir := wd
	for {
		candidate := filepath.Join(dir, "database", "migrations")

		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			return candidate, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("database/migrations not found from %s", wd)
		}

		dir = parent
	}
}

// Apply runs pending goose migrations in databaseURL.
func Apply(ctx context.Context, databaseURL, migrationsDir string) error {
	provider, sqlDB, err := newProvider(databaseURL, migrationsDir)
	if err != nil {
		return err
	}
	defer closeSQL(sqlDB)

	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}

// CheckCurrent refuses to continue when goose migrations are pending.
func CheckCurrent(ctx context.Context, databaseURL, migrationsDir string) error {
	provider, sqlDB, err := newProvider(databaseURL, migrationsDir)
	if err != nil {
		return err
	}
	defer closeSQL(sqlDB)

	pending, err := provider.HasPending(ctx)
	if err != nil {
		return fmt.Errorf("check migrations: %w", err)
	}

	if pending {
		current, target, verErr := provider.GetVersions(ctx)
		if verErr != nil {
			return fmt.Errorf("pending database migrations; apply them with ./migrate-local up")
		}

		return fmt.Errorf("pending database migrations (current %d, target %d); apply them with ./migrate-local up", current, target)
	}

	return nil
}

// WaitCurrent waits until goose migrations are current, or until ctx is done.
func WaitCurrent(ctx context.Context, databaseURL, migrationsDir string) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var last error
	for {
		last = CheckCurrent(ctx, databaseURL, migrationsDir)
		if last == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for migrations: %w", last)
		case <-ticker.C:
		}
	}
}

func newProvider(databaseURL, migrationsDir string) (*goose.Provider, *sql.DB, error) {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationsDir))
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("goose provider: %w", err)
	}

	return provider, sqlDB, nil
}

func closeSQL(sqlDB *sql.DB) {
	_ = sqlDB.Close()
}
