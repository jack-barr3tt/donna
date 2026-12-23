package db_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/db"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestComponentBoundariesMigrationEmpty(t *testing.T) {
	pool := testdb.OpenEmpty(t)
	ctx := context.Background()
	url := pool.Config().ConnConfig.ConnString()
	dir, err := db.MigrationsDir()
	require.NoError(t, err)

	require.NoError(t, db.Apply(ctx, url, dir))
	require.NoError(t, db.CheckCurrent(ctx, url, dir))

	assertTables(t, pool, []string{"agent_runs", "plans", "tool_calls", "tool_credentials"}, true)
	assertTables(t, pool, []string{"triage_runs", "actions", "integration_credentials"}, false)

	require.NoError(t, gooseTo(t, url, dir, 7, false))
	assertTables(t, pool, []string{"triage_runs", "actions", "integration_credentials"}, true)
	assertTables(t, pool, []string{"agent_runs", "plans", "tool_calls", "tool_credentials"}, false)
}

func TestComponentBoundariesMigrationFromTriageData(t *testing.T) {
	pool := testdb.OpenEmpty(t)
	ctx := context.Background()
	url := pool.Config().ConnConfig.ConnString()
	dir, err := db.MigrationsDir()
	require.NoError(t, err)

	require.NoError(t, gooseTo(t, url, dir, 7, true))

	id := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO captures (id, source, body, captured_at, captured_tz, trust, status)
		VALUES ($1, 'text', 'old plan', $2, 'Europe/London', 'trusted', 'awaiting_approval')
	`, id, time.Now())
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO integration_credentials (integration, name, ciphertext)
		VALUES ('vikunja', 'token', '\x00')
	`)
	require.NoError(t, err)

	require.NoError(t, db.Apply(ctx, url, dir))

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM captures WHERE id = $1`, id).Scan(&status))
	assert.Equal(t, "queued", status)

	var server string
	require.NoError(t, pool.QueryRow(ctx, `SELECT server FROM tool_credentials WHERE name = 'token'`).Scan(&server))
	assert.Equal(t, "vikunja", server)

	require.NoError(t, gooseTo(t, url, dir, 7, false))
	assertTables(t, pool, []string{"triage_runs", "integration_credentials"}, true)
}

func gooseTo(t *testing.T, databaseURL, migrationsDir string, version int64, up bool) error {
	t.Helper()

	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}

	defer func() { _ = sqlDB.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationsDir))
	if err != nil {
		return err
	}

	if up {
		_, err = provider.UpTo(context.Background(), version)
		return err
	}

	_, err = provider.DownTo(context.Background(), version)

	return err
}

func assertTables(t *testing.T, pool *pgxpool.Pool, names []string, want bool) {
	t.Helper()

	for _, name := range names {
		var exists bool
		require.NoError(t, pool.QueryRow(context.Background(), `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, name).Scan(&exists))
		assert.Equal(t, want, exists, name)
	}
}
