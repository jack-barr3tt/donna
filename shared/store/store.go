// Package store runs every SQL operation against Donna tables.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB is the query surface shared by the pool and a transaction.
type DB interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store holds the Postgres pool.
type Store struct {
	pool *pgxpool.Pool
	db   DB
}

// New returns a store over pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, db: pool}
}

// Pool returns the underlying pool for River and health checks.
func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// DB returns the pool or the current transaction.
func (s *Store) DB() DB {
	return s.db
}

// Begin starts a transaction.
func (s *Store) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}

	return tx, nil
}

// WithTx runs fn in a transaction. The store passed to fn uses that transaction.
func (s *Store) WithTx(ctx context.Context, fn func(*Store) error) error {
	_, err := WithTx(ctx, s, func(st *Store) (struct{}, error) {
		return struct{}{}, fn(st)
	})

	return err
}

// WithTx runs fn in a transaction and returns its result.
func WithTx[T any](ctx context.Context, s *Store, fn func(*Store) (T, error)) (T, error) {
	var zero T

	tx, err := s.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	got, err := fn(&Store{pool: s.pool, db: tx})
	if err != nil {
		return zero, err
	}

	if err := tx.Commit(ctx); err != nil {
		return zero, fmt.Errorf("commit: %w", err)
	}

	return got, nil
}

// InTx runs fn on a store bound to a transaction. If s is already in a
// transaction, fn uses s.
func (s *Store) InTx(ctx context.Context, fn func(*Store) error) error {
	_, err := InTx(ctx, s, func(st *Store) (struct{}, error) {
		return struct{}{}, fn(st)
	})

	return err
}

// InTx runs fn on a store bound to a transaction and returns its result.
// If s is already in a transaction, fn uses s.
func InTx[T any](ctx context.Context, s *Store, fn func(*Store) (T, error)) (T, error) {
	if s.Tx() != nil {
		return fn(s)
	}

	return WithTx(ctx, s, fn)
}

// Tx returns the current transaction, or nil when the store is using the pool.
func (s *Store) Tx() pgx.Tx {
	tx, _ := s.db.(pgx.Tx)
	return tx
}

// RequireTx returns the current transaction.
func (s *Store) RequireTx() (pgx.Tx, error) {
	tx := s.Tx()
	if tx == nil {
		return nil, fmt.Errorf("transaction required")
	}

	return tx, nil
}

// Using returns a store that runs queries on tx.
func (s *Store) Using(tx pgx.Tx) *Store {
	return &Store{pool: s.pool, db: tx}
}
