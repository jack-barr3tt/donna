package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jack-barr3tt/donna/backend/db"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
)

func TestCheckCurrentPending(t *testing.T) {
	pool := testdb.OpenEmpty(t)
	cfg := pool.Config().ConnConfig
	databaseURL := cfg.ConnString()

	dir, err := db.MigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	err = db.CheckCurrent(context.Background(), databaseURL, dir)
	if err == nil {
		t.Fatal("expected pending migrations error")
	}
	if !strings.Contains(err.Error(), "pending database migrations") {
		t.Fatalf("error = %q, want pending database migrations", err)
	}
}

func TestCheckCurrentAfterApply(t *testing.T) {
	pool := testdb.Open(t)
	dir, err := db.MigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CheckCurrent(context.Background(), pool.Config().ConnConfig.ConnString(), dir); err != nil {
		t.Fatal(err)
	}
}
