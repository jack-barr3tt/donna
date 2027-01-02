package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	agent "github.com/jack-barr3tt/donna/agent/loop"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/config"
	"github.com/jack-barr3tt/donna/shared/db"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	secretstore "github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/servers"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func main() {
	if err := run(); err != nil {
		slog.Error("donna agent exited", "err", err)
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

	svc := threads.New(pool, nil)

	blobs, err := attachments.NewS3Store(ctx, attachments.S3Config{
		Endpoint:  cfg.Storage.Endpoint,
		Region:    cfg.Storage.Region,
		Bucket:    cfg.Storage.Bucket,
		AccessKey: secrets.StorageAccessKey,
		SecretKey: secrets.StorageSecretKey,
	})
	if err != nil {
		return err
	}

	attSvc, err := attachments.New(pool, svc, attachments.Options{
		Store:               blobs,
		MaxBytes:            cfg.Storage.MaxBytes,
		AudioAfterResolved:  cfg.Retention.AudioAfterResolved,
		ImagesAfterResolved: cfg.Retention.ImagesAfterResolved,
	})
	if err != nil {
		return err
	}

	secretStore, err := secretstore.New(pool, secrets.EncryptionKey)
	if err != nil {
		return err
	}

	toolCreds, err := tools.NewCredentials(pool, secrets.EncryptionKey)
	if err != nil {
		return err
	}

	catalogue := tools.New(tools.Options{
		Store:           tools.NewStore(pool, toolCreds),
		Files:           tools.ThreadFiles(attSvc),
		PublicURL:       cfg.Server.PublicURL,
		ResultMaxTokens: cfg.Agent.ToolResultMaxTokens,
	})

	if err := servers.RegisterOwn(catalogue, cfg); err != nil {
		return err
	}

	if err := catalogue.Start(ctx); err != nil {
		return err
	}
	defer func() {
		if err := catalogue.Close(); err != nil {
			slog.Error("close tool catalogue", "err", err)
		}
	}()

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

	planSvc := plans.New(pool, svc)
	questionsSvc := questions.New(pool, svc)
	planSvc.SetQuestions(questionsSvc)
	planSvc.SetCatalogue(catalogue)

	workers := jobs.NewWorkers()
	runner := agent.New(agent.Options{
		Threads:     svc,
		Plans:       planSvc,
		Questions:   questionsSvc,
		Attachments: attSvc,
		Images:      media.NewCache(cfg.Agent.ImageMaxEdgePx),
		Vision:      runtime.ChatVision,
		Store:       store.New(pool),
		Reader:      catalogue.Reader(),
		Chat:        func() inference.Chat { return runtime.Chat() },
		Model:       runtime.ChatModel,
		Hints:       memSvc.Hints,
		MaxTurns:    cfg.Agent.MaxTurns,
		Limits: agent.Limits{
			MaxCallsPerPlan:     cfg.Agent.MaxCallsPerPlan,
			MaxQuestionsPerTurn: cfg.Agent.MaxQuestionsPerTurn,
			ContextMaxTokens:    cfg.Agent.ContextMaxTokens,
		},
	})
	agent.AddWorker(workers, runner, func() inference.Chat { return runtime.Chat() }, runtime.ChatModel)

	jobClient, err := jobs.NewWithQueues(pool, workers, map[string]int{
		jobs.QueueAgent: 1,
	}, jobs.Options{FetchPollInterval: cfg.Jobs.FetchPollInterval})
	if err != nil {
		return err
	}

	svc.SetJobs(jobClient)
	svc.SetSummaries(cfg.Threads.Summaries)
	svc.SetSummaryIdle(cfg.Threads.SummaryIdle)
	planSvc.SetJobs(jobClient)

	if err := jobClient.Start(ctx); err != nil {
		return err
	}

	if n, err := svc.RecoverStuckAgent(ctx); err != nil {
		return fmt.Errorf("recover stuck agent threads: %w", err)
	} else if n > 0 {
		slog.Info("recovered stuck agent threads", "count", n)
	}

	if err := jobs.SyncQueue(ctx, jobClient, jobs.QueueAgent, catalogue.Ready); err != nil {
		return err
	}

	jobs.HoldQueue(ctx, jobClient, jobs.QueueAgent, 2*time.Second, catalogue.Ready)

	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := jobClient.Stop(stopCtx); err != nil {
			slog.Error("stop river", "err", err)
		}
	}()

	slog.Info("agent worker started")
	<-ctx.Done()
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
