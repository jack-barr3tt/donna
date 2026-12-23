package auth

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunCLI handles `donna apikey …`.
func RunCLI(ctx context.Context, pool *pgxpool.Pool, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: donna apikey create --name <device> | donna apikey revoke --id <uuid> | donna apikey revoke --name <device>")
	}

	store := NewStore(pool)

	switch args[0] {
	case "create":
		fs := flag.NewFlagSet("apikey create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)

		name := fs.String("name", "", "device name")
		if err := fs.Parse(args[1:]); err != nil {
			return fmt.Errorf("apikey create: %w", err)
		}

		dev, key, err := store.Create(ctx, *name)
		if err != nil {
			return err
		}

		_, err = fmt.Fprintf(stdout, "id: %s\nname: %s\nkey: %s\n", dev.ID, dev.Name, key)

		return err
	case "revoke":
		fs := flag.NewFlagSet("apikey revoke", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		idFlag := fs.String("id", "", "device id")

		name := fs.String("name", "", "device name")
		if err := fs.Parse(args[1:]); err != nil {
			return fmt.Errorf("apikey revoke: %w", err)
		}

		var id uuid.UUID

		if *idFlag != "" {
			parsed, err := uuid.Parse(*idFlag)
			if err != nil {
				return fmt.Errorf("invalid device id: %w", err)
			}

			id = parsed
		}

		n, err := store.Revoke(ctx, id, *name)
		if err != nil {
			return err
		}

		if n == 0 {
			return fmt.Errorf("no active device matched")
		}

		_, err = fmt.Fprintf(stdout, "revoked %d device(s)\n", n)

		return err
	default:
		return fmt.Errorf("unknown apikey command %q", args[0])
	}
}
