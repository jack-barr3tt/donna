package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jack-barr3tt/donna/shared/config"
	"github.com/jack-barr3tt/donna/shared/db"
	"github.com/jack-barr3tt/donna/shared/mcprunner"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func main() {
	if err := run(); err != nil {
		slog.Error("donna mcp-runner exited", "err", err)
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

	creds, err := tools.NewCredentials(pool, secrets.EncryptionKey)
	if err != nil {
		return err
	}

	svc := mcprunner.New(mcprunner.Options{Store: tools.NewStore(pool, creds)})
	if err := svc.Start(ctx); err != nil {
		return err
	}
	defer svc.Close()

	server := &http.Server{Addr: cfg.MCPRunner.Listen, Handler: svc.Handler()}

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = server.Shutdown(shutdownCtx)
	}()

	slog.Info("listening", "addr", cfg.MCPRunner.Listen)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("listen: %w", err)
	}

	slog.Info("shutdown complete")

	return nil
}
