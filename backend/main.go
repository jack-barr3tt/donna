package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/db"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

func main() {
	if err := run(); err != nil {
		slog.Error("donna exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	secrets, err := config.LoadSecrets()
	if err != nil {
		return err
	}

	configFlag := flag.String("config", "", "path to config.yaml")
	flag.Parse()

	cfg, err := config.Load(config.ResolvePath(*configFlag))
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, secrets.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	migrationsDir, err := db.MigrationsDir()
	if err != nil {
		return err
	}
	if err := db.CheckCurrent(ctx, secrets.DatabaseURL, migrationsDir); err != nil {
		return err
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		return err
	}

	workers := jobs.NewWorkers()
	jobClient, err := jobs.New(pool, workers)
	if err != nil {
		return err
	}
	// River refuses Start until at least one worker is registered. Ticket 003 adds the triage worker.
	_ = jobClient

	app := fiber.New()
	api.RegisterHandlers(app, api.NewServer())

	slog.Info("listening", "addr", cfg.Server.Listen)
	if err := app.Listen(cfg.Server.Listen, fiber.ListenConfig{
		DisableStartupMessage: true,
		GracefulContext:       ctx,
	}); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	slog.Info("shutdown complete")
	return nil
}
