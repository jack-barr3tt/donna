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

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/config"
	"github.com/jack-barr3tt/donna/shared/db"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/memory"
	secretstore "github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("donna memory exited", "err", err)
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

	if err := prepareDB(ctx, secrets.DatabaseURL, pool); err != nil {
		return err
	}

	secretStore, err := secretstore.New(pool, secrets.EncryptionKey)
	if err != nil {
		return err
	}

	settingsStore := inference.NewStore(pool, secretStore)

	runtime, err := inference.NewRuntime(ctx, settingsStore, inference.RuntimeConfig{
		Timeout:    cfg.Inference.LLM.Timeout,
		Dimensions: cfg.Inference.Embedding.Dimensions,
	})
	if err != nil {
		return err
	}

	runtime.SetRecorder(inference.NewStoreRecorder(store.New(pool)))

	memSvc := memory.New(pool, memory.Options{
		TopK:   cfg.Memory.RetrievalTopK,
		Search: cfg.Memory.Search,
	})
	memSvc.SetEmbedder(func() inference.Embedder { return runtime.Embedding() }, runtime.EmbeddingModel)
	runtime.SetOnEmbeddingChange(memSvc.OnEmbeddingSettingsChanged)

	workers := jobs.NewWorkers()
	memory.AddWorker(workers, memSvc)

	jobClient, err := jobs.NewWithQueues(pool, workers, map[string]int{
		jobs.QueueEmbed: 10,
	}, jobs.Options{FetchPollInterval: cfg.Jobs.FetchPollInterval})
	if err != nil {
		return err
	}

	memSvc.SetJobs(jobClient)

	if err := jobClient.Start(ctx); err != nil {
		return err
	}

	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := jobClient.Stop(stopCtx); err != nil {
			slog.Error("stop river", "err", err)
		}
	}()

	if err := memSvc.CatchUpEmbeddings(ctx); err != nil {
		slog.Error("catch up memory embeddings", "err", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/mcp", memSvc.Handler())
	mux.Handle("/mcp/", memSvc.Handler())
	server := &http.Server{Addr: cfg.Memory.Listen, Handler: mux}

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = server.Shutdown(shutdownCtx)
	}()

	slog.Info("listening", "addr", cfg.Memory.Listen)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("listen: %w", err)
	}

	slog.Info("shutdown complete")

	return nil
}

func prepareDB(ctx context.Context, databaseURL string, pool *pgxpool.Pool) error {
	migrationsDir, err := db.MigrationsDir()
	if err != nil {
		return err
	}

	if err := db.WaitCurrent(ctx, databaseURL, migrationsDir); err != nil {
		return err
	}

	return jobs.Migrate(ctx, pool)
}
