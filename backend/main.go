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

	if _, err := config.LoadSecrets(); err != nil {
		return err
	}

	configFlag := flag.String("config", "", "path to config.yaml")
	flag.Parse()

	cfg, err := config.Load(config.ResolvePath(*configFlag))
	if err != nil {
		return err
	}

	app := fiber.New()
	api.RegisterHandlers(app, api.NewServer())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
