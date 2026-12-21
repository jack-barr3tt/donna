package db_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/db"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestCheckCurrentPending(t *testing.T) {
	pool := testdb.OpenEmpty(t)
	cfg := pool.Config().ConnConfig
	databaseURL := cfg.ConnString()

	dir, err := db.MigrationsDir()
	require.NoError(t, err)
	err = db.CheckCurrent(context.Background(), databaseURL, dir)
	require.Error(t, err)
	assert.ErrorContains(t, err, "pending database migrations")
}

func TestCheckCurrentAfterApply(t *testing.T) {
	pool := testdb.Open(t)
	dir, err := db.MigrationsDir()
	require.NoError(t, err)
	require.NoError(t, db.CheckCurrent(context.Background(), pool.Config().ConnConfig.ConnString(), dir))
}
