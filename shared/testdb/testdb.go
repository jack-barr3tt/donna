// Package testdb starts one pgvector container per test package, or uses TEST_DATABASE_URL when that variable is set, and clones a migrated template database for each test.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/jack-barr3tt/donna/shared/db"
	"github.com/jack-barr3tt/donna/shared/jobs"
)

const image = "pgvector/pgvector:pg17"

var (
	setupOnce    sync.Once
	setupErr     error
	adminURL     string
	templateName string
)

// Open returns a pool on an isolated clone of the migrated template database.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return open(t, true)
}

// OpenEmpty returns a pool on an empty database with no goose migrations applied.
func OpenEmpty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return open(t, false)
}

func open(t *testing.T, migrated bool) *pgxpool.Pool {
	t.Helper()
	setupOnce.Do(setup)

	if setupErr != nil {
		t.Fatalf("testdb setup: %v", setupErr)
	}

	name := "t" + randomHex(8)
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer closeConn(admin)

	create := fmt.Sprintf("CREATE DATABASE %s", pgx.Identifier{name}.Sanitize())
	if migrated {
		create += " TEMPLATE " + pgx.Identifier{templateName}.Sanitize()
	}

	if _, err := admin.Exec(ctx, create); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	dbURL, err := withDatabase(adminURL, name)
	if err != nil {
		t.Fatalf("database url: %v", err)
	}

	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect %s: %v", name, err)
	}

	t.Cleanup(func() {
		pool.Close()

		dropCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		conn, err := pgx.Connect(dropCtx, adminURL)
		if err != nil {
			t.Errorf("drop connect: %v", err)
			return
		}
		defer closeConn(conn)

		if _, err := conn.Exec(dropCtx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database %s: %v", name, err)
		}
	})

	return pool
}

func setup() {
	ctx := context.Background()

	if raw := os.Getenv("TEST_DATABASE_URL"); raw != "" {
		adminURL = raw
		templateName = "donna_tmpl_" + randomHex(8)
	} else {
		ctr, err := postgres.Run(ctx, image,
			postgres.WithDatabase("donna"),
			postgres.WithUsername("donna"),
			postgres.WithPassword("donna"),
			postgres.BasicWaitStrategies(),
		)
		if err != nil {
			setupErr = fmt.Errorf("start pgvector: %w", err)
			return
		}

		baseURL, err := ctr.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			setupErr = fmt.Errorf("connection string: %w", err)
			return
		}

		adminURL = baseURL
		templateName = "donna_template"
	}

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		setupErr = fmt.Errorf("admin connect: %w", err)
		return
	}

	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{templateName}.Sanitize()); err != nil {
		closeConn(admin)

		setupErr = fmt.Errorf("create template: %w", err)

		return
	}

	closeConn(admin)

	templateURL, err := withDatabase(adminURL, templateName)
	if err != nil {
		setupErr = err
		return
	}

	migrationsDir, err := db.MigrationsDir()
	if err != nil {
		setupErr = err
		return
	}

	if err := db.Apply(ctx, templateURL, migrationsDir); err != nil {
		setupErr = err
		return
	}

	pool, err := db.Connect(ctx, templateURL)
	if err != nil {
		setupErr = err
		return
	}

	if err := jobs.Migrate(ctx, pool); err != nil {
		pool.Close()

		setupErr = err

		return
	}

	pool.Close()
}

func closeConn(conn *pgx.Conn) {
	_ = conn.Close(context.Background())
}

func withDatabase(raw, name string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}

	u.Path = "/" + name

	return u.String(), nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}

	return hex.EncodeToString(b)
}
