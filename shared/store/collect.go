package store

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func collect[T any](rows pgx.Rows, op string, scan func(rowScanner) (T, error)) ([]T, error) {
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) {
		return scan(row)
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	if out == nil {
		return []T{}, nil
	}

	return out, nil
}

func collectUUIDs(rows pgx.Rows, op string) ([]uuid.UUID, error) {
	return collect(rows, op, func(row rowScanner) (uuid.UUID, error) {
		var id uuid.UUID
		if err := row.Scan(&id); err != nil {
			return uuid.Nil, err
		}

		return id, nil
	})
}

func collectScan[T any](rows pgx.Rows, op string, dest func(*T) []any, after func(*T)) ([]T, error) {
	return collect(rows, op, func(row rowScanner) (T, error) {
		var rec T
		if err := row.Scan(dest(&rec)...); err != nil {
			var zero T
			return zero, err
		}

		if after != nil {
			after(&rec)
		}

		return rec, nil
	})
}
