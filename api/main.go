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

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/api/robotapi"
	"github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/api/webui"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/clarifications"
	"github.com/jack-barr3tt/donna/shared/config"
	"github.com/jack-barr3tt/donna/shared/db"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	secretstore "github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/servers/js"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func main() {
	if err := run(); err != nil {
		slog.Error("donna api exited", "err", err)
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

	toolCreds, err := tools.NewCredentials(pool, secrets.EncryptionKey)
	if err != nil {
		return err
	}

	catalogue := tools.New(tools.Options{
		Store:           tools.NewStore(pool, toolCreds),
		PublicURL:       cfg.Server.PublicURL,
		ResultMaxTokens: cfg.Agent.ToolResultMaxTokens,
	})

	memSvc := memory.New(pool, memory.Options{
		TopK:              cfg.Memory.RetrievalTopK,
		PinnedTokenBudget: cfg.Memory.PinnedTokenBudget,
		Search:            cfg.Memory.Search,
	})

	if err := registerOwnHTTP(catalogue, cfg); err != nil {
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

	planSvc := plans.New(pool, svc, cfg.Agent.MaxRounds)
	clarifySvc := clarifications.New(pool, svc)
	planSvc.SetClarifications(clarifySvc)
	planSvc.SetMemory(memSvc)
	planSvc.SetImages(attSvc, media.NewCache(cfg.Agent.ImageMaxEdgePx), runtime.ChatVision)

	workers := jobs.NewWorkers()
	plans.AddWorker(workers, planSvc)
	attachments.AddWorker(workers, attSvc)
	memSvc.SetEmbedder(func() inference.Embedder { return runtime.Embedding() }, runtime.EmbeddingModel)
	runtime.SetOnEmbeddingChange(memSvc.OnEmbeddingSettingsChanged)

	jobClient, err := jobs.NewWithQueues(pool, workers, map[string]int{
		jobs.QueueDefault: 10,
	}, attachments.PeriodicJob())
	if err != nil {
		return err
	}

	svc.SetJobs(jobClient)
	planSvc.SetJobs(jobClient)
	planSvc.SetExecutor(catalogue.Executor())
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

	ui, err := jobClient.UIHandler(ctx, logger, "/river")
	if err != nil {
		return err
	}

	accounts, err := auth.New(pool, secrets.JWTSecret)
	if err != nil {
		return err
	}

	if err := accounts.ApplyDevAccount(ctx, cfg.Server.PublicURL, os.Getenv("DONNA_DEV_ACCOUNT")); err != nil {
		return err
	}

	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, svc)
	syncsvc.RegisterAttachments(reg)
	syncsvc.RegisterAgent(reg)
	syncsvc.RegisterPlans(reg, planSvc)
	syncsvc.RegisterClarifications(reg, clarifySvc)
	syncsvc.RegisterMemory(reg, memSvc)
	syncService := syncsvc.New(pool, reg, cfg.Sync.PushBatchLimit, cfg.Sync.PullLimit)
	app := api.NewAppWithBodyLimit(int(cfg.Storage.MaxBytes))
	app.Use(cors.New(cors.Config{
		AllowHeaders: []string{"Authorization", "Content-Type", "X-Capture-Id"},
	}))
	app.Use(auth.Middleware(accounts, api.RequiresAuth, api.APIPath, api.RobotAPIPath))
	apiServer := api.NewServer(svc, accounts, syncService, attSvc)
	apiServer.SetAuth(accounts)
	apiServer.SetRobots(accounts)
	apiServer.SetDatabase(pool)
	apiServer.SetInference(runtime.ChatProbe(), runtime.EmbeddingProbe())
	apiServer.SetInferenceRuntime(runtime)
	apiServer.SetPlans(planSvc)
	apiServer.SetClarifications(clarifySvc)
	apiServer.SetTools(catalogue)
	apiServer.SetMemory(memSvc)
	api.RegisterHandlers(app, apiServer)
	robotapi.RegisterHandlers(app, apiServer)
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

func registerOwnHTTP(catalogue *tools.Catalogue, cfg *config.Config) error {
	allow := map[string]tools.Allow{}
	for name, item := range memory.Allow() {
		allow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	if err := catalogue.RegisterHTTP(tools.OwnHTTPServer{
		Name:  memory.ServerName,
		URL:   cfg.Memory.URL,
		Trust: string(tools.TrustTrusted),
		Note:  memory.ServerNote,
		Tools: allow,
	}); err != nil {
		return err
	}

	jsAllow := map[string]tools.Allow{}
	for name, item := range js.Allow() {
		jsAllow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	return catalogue.RegisterHTTP(tools.OwnHTTPServer{
		Name:  js.ServerName,
		URL:   cfg.JS.URL,
		Trust: string(tools.TrustTrusted),
		Note:  js.ServerNote,
		Tools: jsAllow,
	})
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
