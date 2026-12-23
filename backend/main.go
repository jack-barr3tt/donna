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

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/agent"
	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/clarifications"
	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/db"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/jobs"
	"github.com/jack-barr3tt/donna/backend/plans"
	secretstore "github.com/jack-barr3tt/donna/backend/secrets"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
	"github.com/jack-barr3tt/donna/backend/tools"
	"github.com/jack-barr3tt/donna/backend/webui"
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

	if len(os.Args) > 1 && os.Args[1] == "apikey" {
		return runAPIKey(secrets, os.Args[2:])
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

	svc := captures.New(pool, nil)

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

	if _, err := tools.NewCredentials(pool, secrets.EncryptionKey); err != nil {
		return err
	}

	catalogue := tools.New(tools.Options{
		Servers:         cfg.Tools.Servers,
		ResultMaxTokens: cfg.Agent.ToolResultMaxTokens,
	})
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

	planSvc := plans.New(pool, svc, cfg.Agent.MaxRounds)
	clarifySvc := clarifications.New(pool, svc)
	planSvc.SetClarifications(clarifySvc)

	workers := jobs.NewWorkers()
	runner := agent.New(agent.Options{
		Core:   planSvc,
		Reader: catalogue.Reader(),
		Chat:   func() inference.Chat { return runtime.Chat() },
		Model:  runtime.ChatModel,
		Limits: agent.Limits{
			MaxCallsPerPlan:      cfg.Agent.MaxCallsPerPlan,
			MaxQuestionsPerRound: cfg.Agent.MaxQuestionsPerRound,
			MaxPureTurns:         cfg.Agent.MaxPureTurns,
			MaxPureCallsPerTurn:  cfg.Agent.MaxPureCallsPerTurn,
			ContextMaxTokens:     cfg.Agent.ContextMaxTokens,
		},
	})
	agent.AddWorker(workers, runner, func() inference.Chat { return runtime.Chat() }, runtime.ChatModel)
	plans.AddWorker(workers, planSvc)
	attachments.AddWorker(workers, attSvc)

	jobClient, err := jobs.New(pool, workers, attachments.PeriodicJob())
	if err != nil {
		return err
	}

	svc.SetJobs(jobClient)
	planSvc.SetJobs(jobClient)
	planSvc.SetExecutor(catalogue.Executor())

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

	ui, err := jobClient.UIHandler(ctx, logger, "/river")
	if err != nil {
		return err
	}

	devices := auth.NewStore(pool)
	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, svc)
	syncsvc.RegisterAttachments(reg)
	syncsvc.RegisterAgent(reg)
	syncsvc.RegisterPlans(reg, planSvc)
	syncsvc.RegisterClarifications(reg, clarifySvc)
	syncService := syncsvc.New(pool, reg, cfg.Sync.PushBatchLimit, cfg.Sync.PullLimit)
	app := api.NewAppWithBodyLimit(int(cfg.Storage.MaxBytes))
	app.Use(cors.New(cors.Config{
		AllowHeaders: []string{"Authorization", "Content-Type", "X-Capture-Id"},
	}))
	app.Use(auth.Middleware(devices))
	apiServer := api.NewServer(svc, devices, syncService, attSvc)
	apiServer.SetDatabase(pool)
	apiServer.SetInference(runtime.ChatProbe(), runtime.EmbeddingProbe())
	apiServer.SetInferenceRuntime(runtime)
	apiServer.SetPlans(planSvc)
	apiServer.SetClarifications(clarifySvc)
	apiServer.SetTools(catalogue)
	api.RegisterHandlers(app, apiServer)
	app.All("/river", adaptor.HTTPHandler(ui))
	app.All("/river/*", adaptor.HTTPHandler(ui))
	webui.Mount(app, webui.FindDist())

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

func runAPIKey(secrets config.Secrets, args []string) error {
	ctx := context.Background()

	pool, err := db.Connect(ctx, secrets.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := prepareDB(ctx, secrets.DatabaseURL, pool); err != nil {
		return err
	}

	return auth.RunCLI(ctx, pool, args, os.Stdout)
}

func prepareDB(ctx context.Context, databaseURL string, pool *pgxpool.Pool) error {
	migrationsDir, err := db.MigrationsDir()
	if err != nil {
		return err
	}

	if err := db.CheckCurrent(ctx, databaseURL, migrationsDir); err != nil {
		return err
	}

	if err := jobs.Migrate(ctx, pool); err != nil {
		return err
	}

	return nil
}
