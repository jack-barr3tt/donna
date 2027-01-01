package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/auth"
	catmcp "github.com/jack-barr3tt/donna/shared/catalogue"
	"github.com/jack-barr3tt/donna/shared/config"
	"github.com/jack-barr3tt/donna/shared/db"
	"github.com/jack-barr3tt/donna/shared/followups"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/memory"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/registry"
	secretstore "github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/servers"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/summaries"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
	"github.com/jack-barr3tt/donna/shared/threads"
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
		MCPRunnerURL:    cfg.MCPRunner.URL,
	})

	memSvc := memory.New(pool, memory.Options{
		TopK:   cfg.Memory.RetrievalTopK,
		Search: cfg.Memory.Search,
	})

	followSvc := followups.New(pool, svc, followups.Options{
		MaxChainDepth: cfg.Followups.MaxChainDepth,
		MaxDelay:      cfg.Followups.MaxDelay,
	})

	if err := servers.RegisterOwn(catalogue, cfg); err != nil {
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

	planSvc := plans.New(pool, svc)
	questionsSvc := questions.New(pool, svc)
	planSvc.SetQuestions(questionsSvc)
	planSvc.SetCatalogue(catalogue)

	svc.SetSummaries(cfg.Threads.Summaries)
	svc.SetSummaryIdle(cfg.Threads.SummaryIdle)
	summarySvc := summaries.New(pool, svc, planSvc, questionsSvc, func() inference.Chat { return runtime.Summary() }, cfg.Threads.SummaryIdle)
	summarySvc.SetEnabled(cfg.Threads.Summaries)

	workers := jobs.NewWorkers()
	plans.AddWorker(workers, planSvc)
	followups.AddWorker(workers, followSvc)
	attachments.AddWorker(workers, attSvc)
	summaries.AddWorker(workers, summarySvc)
	memSvc.SetEmbedder(func() inference.Embedder { return runtime.Embedding() }, runtime.EmbeddingModel)
	runtime.SetOnEmbeddingChange(memSvc.OnEmbeddingSettingsChanged)

	jobClient, err := jobs.NewWithQueues(pool, workers, map[string]int{
		jobs.QueueDefault: 10,
		jobs.QueueExecute: 10,
	}, jobs.Options{FetchPollInterval: cfg.Jobs.FetchPollInterval}, attachments.PeriodicJob())
	if err != nil {
		return err
	}

	svc.SetJobs(jobClient)
	planSvc.SetJobs(jobClient)
	summarySvc.SetJobs(jobClient)
	planSvc.SetExecutor(catalogue.Executor())
	memSvc.SetJobs(jobClient)
	followSvc.SetJobs(jobClient)

	mcpStop, err := startFollowupMCP(cfg.Followups.Listen, followSvc)
	if err != nil {
		return err
	}
	defer mcpStop()

	catalogueStop, err := startCatalogueMCP(cfg.Catalogue.Listen, catalogue.Reader())
	if err != nil {
		return err
	}
	defer catalogueStop()

	if err := catalogue.Start(ctx); err != nil {
		return err
	}

	if err := jobClient.Start(ctx); err != nil {
		return err
	}

	if err := jobs.SyncQueue(ctx, jobClient, jobs.QueueExecute, catalogue.Ready); err != nil {
		return err
	}

	jobs.HoldQueue(ctx, jobClient, jobs.QueueExecute, 2*time.Second, catalogue.Ready)
	defer func() {
		if err := catalogue.Close(); err != nil {
			slog.Error("close tool catalogue", "err", err)
		}
	}()

	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := jobClient.Stop(stopCtx); err != nil {
			slog.Error("stop river", "err", err)
		}
	}()

	ui, err := jobClient.UIHandler(ctx, logger, "/api/river")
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
	syncsvc.RegisterThreads(reg, svc)
	syncsvc.RegisterMessages(reg)
	syncsvc.RegisterAttachments(reg)
	syncsvc.RegisterAgent(reg)
	syncsvc.RegisterPlans(reg, planSvc)
	syncsvc.RegisterQuestions(reg, questionsSvc)
	syncsvc.RegisterMemory(reg, memSvc)
	syncsvc.RegisterFollowups(reg, followSvc)
	syncService := syncsvc.New(pool, reg, cfg.Sync.PushBatchLimit, cfg.Sync.PullLimit)
	app := api.NewAppWithBodyLimit(int(cfg.Storage.MaxBytes))
	app.Use(cors.New(cors.Config{
		AllowHeaders: []string{"Authorization", "Content-Type", "X-Thread-Id"},
	}))
	app.Use(auth.Middleware(accounts, api.RequiresAuth, api.OperationID))
	apiServer := api.NewServer(svc, accounts, syncService, attSvc)
	apiServer.SetAuth(accounts)
	apiServer.SetRobots(accounts)
	apiServer.SetDatabase(pool)
	apiServer.SetInference(runtime.ChatProbe(), runtime.SummaryProbe(), runtime.EmbeddingProbe())
	apiServer.SetInferenceRuntime(runtime)
	apiServer.SetUsage(store.New(pool))
	apiServer.SetPlans(planSvc)
	apiServer.SetQuestions(questionsSvc)
	apiServer.SetTools(catalogue)
	apiServer.SetRegistry(registry.New(cfg.Registry.URL))
	apiServer.SetMemory(memSvc)
	apiServer.SetFollowups(followSvc)
	apiServer.SetThreadSummaries(cfg.Threads.Summaries)
	apiServer.SetLivePool(pool)
	apiServer.StartLive(ctx)
	api.RegisterHandlers(app, apiServer)
	apiServer.RegisterLive(app)
	app.All("/api/river", adaptor.HTTPHandler(ui))
	app.All("/api/river/*", adaptor.HTTPHandler(ui))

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

func startFollowupMCP(listen string, svc *followups.Service) (func(), error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	handler := followups.Handler(svc)
	mux.Handle("/mcp", handler)
	mux.Handle("/mcp/", handler)

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("listen followups: %w", err)
	}

	server := &http.Server{Handler: mux}

	go func() {
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("followups mcp", "err", err)
		}
	}()

	slog.Info("followups mcp listening", "addr", listen)

	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = server.Shutdown(shutdownCtx)
	}, nil
}

func startCatalogueMCP(listen string, reader tools.Reader) (func(), error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	handler := catmcp.Handler(reader)
	mux.Handle("/mcp", handler)
	mux.Handle("/mcp/", handler)

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("listen catalogue: %w", err)
	}

	server := &http.Server{Handler: mux}

	go func() {
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("catalogue mcp", "err", err)
		}
	}()

	slog.Info("catalogue mcp listening", "addr", listen)

	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = server.Shutdown(shutdownCtx)
	}, nil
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
