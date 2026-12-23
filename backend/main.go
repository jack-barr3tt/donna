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
	"github.com/jack-barr3tt/donna/backend/media"
	"github.com/jack-barr3tt/donna/backend/memory"
	"github.com/jack-barr3tt/donna/backend/plans"
	"github.com/jack-barr3tt/donna/backend/robotapi"
	secretstore "github.com/jack-barr3tt/donna/backend/secrets"
	"github.com/jack-barr3tt/donna/backend/servers/js"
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
	allow := map[string]tools.Allow{}

	for name, item := range memory.Allow() {
		allow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	if err := catalogue.RegisterOwn(tools.OwnServer{
		Name:  memory.ServerName,
		Trust: string(tools.TrustTrusted),
		Note:  memory.ServerNote,
		Tools: allow,
		MCP:   memSvc.MCP(),
	}); err != nil {
		return err
	}

	jsAllow := map[string]tools.Allow{}
	for name, item := range js.Allow() {
		jsAllow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	if err := catalogue.RegisterHTTP(tools.OwnHTTPServer{
		Name:  js.ServerName,
		URL:   cfg.JS.URL,
		Trust: string(tools.TrustTrusted),
		Note:  js.ServerNote,
		Tools: jsAllow,
	}); err != nil {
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
	memory.AddWorker(workers, memSvc)
	memSvc.SetEmbedder(func() inference.Embedder { return runtime.Embedding() }, runtime.EmbeddingModel)
	runtime.SetOnEmbeddingChange(memSvc.OnEmbeddingSettingsChanged)

	jobClient, err := jobs.New(pool, workers, attachments.PeriodicJob())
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

	if err := memSvc.CatchUpEmbeddings(ctx); err != nil {
		slog.Error("catch up memory embeddings", "err", err)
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
