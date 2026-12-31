// Package jobs is the only River entry point.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"riverqueue.com/riverui"

	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	schemaName     = "river"
	defaultWorkers = 10
)

// QueueAgent is the single-worker queue used for agent jobs.
const QueueAgent = "agent"

// QueueExecute is the queue used for approved tool calls.
const QueueExecute = "execute"

// QueueEmbed is the queue used for memory embedding jobs.
const QueueEmbed = "embed"

// River types re-exported so other packages do not import River directly.
type (
	JobArgs                   = river.JobArgs
	Job[T JobArgs]            = river.Job[T]
	Workers                   = river.Workers
	Worker[T JobArgs]         = river.Worker[T]
	WorkerDefaults[T JobArgs] = river.WorkerDefaults[T]
	InsertOpts                = river.InsertOpts
	PeriodicJob               = river.PeriodicJob
	PeriodicJobOpts           = river.PeriodicJobOpts
	PeriodicSchedule          = river.PeriodicSchedule
)

// PeriodicInterval returns a schedule that runs every interval.
func PeriodicInterval(interval time.Duration) PeriodicSchedule {
	return river.PeriodicInterval(interval)
}

// NewPeriodicJob returns a periodic job for the River client.
func NewPeriodicJob(schedule PeriodicSchedule, constructor func() (JobArgs, *InsertOpts), opts *PeriodicJobOpts) *PeriodicJob {
	return river.NewPeriodicJob(schedule, constructor, opts)
}

// Client wraps a River client bound to pgx transactions.
type Client struct {
	inner *river.Client[pgx.Tx]
}

// NewWorkers returns an empty worker registry.
func NewWorkers() *Workers {
	return river.NewWorkers()
}

// AddWorker registers a worker for jobs of type T.
func AddWorker[T JobArgs](workers *Workers, worker Worker[T]) {
	river.AddWorker(workers, worker)
}

// Migrate creates the river schema and applies River's migrations.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+schemaName); err != nil {
		return fmt.Errorf("create river schema: %w", err)
	}

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{
		Schema: schemaName,
	})
	if err != nil {
		return fmt.Errorf("river migrator: %w", err)
	}

	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river migrate: %w", err)
	}

	return nil
}

// Options configures a River client.
type Options struct {
	FetchPollInterval time.Duration
}

// New constructs a River client that works every queue. Tests use this.
func New(pool *pgxpool.Pool, workers *Workers, opt Options, periodicJobs ...*PeriodicJob) (*Client, error) {
	return NewWithQueues(pool, workers, map[string]int{
		QueueAgent:         1,
		QueueExecute:       defaultWorkers,
		QueueEmbed:         defaultWorkers,
		river.QueueDefault: defaultWorkers,
	}, opt, periodicJobs...)
}

// NewWithQueues constructs a River client that works only the named queues.
func NewWithQueues(pool *pgxpool.Pool, workers *Workers, queues map[string]int, opt Options, periodicJobs ...*PeriodicJob) (*Client, error) {
	if workers == nil {
		workers = NewWorkers()
	}

	if opt.FetchPollInterval <= 0 {
		opt.FetchPollInterval = time.Second
	}

	cfg := make(map[string]river.QueueConfig, len(queues))
	for name, n := range queues {
		cfg[name] = river.QueueConfig{MaxWorkers: n}
	}

	inner, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:              schemaName,
		Workers:             workers,
		Queues:              cfg,
		PeriodicJobs:        periodicJobs,
		FetchPollInterval:   opt.FetchPollInterval,
		Logger:              slog.Default(),
		SkipUnknownJobCheck: true,
	})
	if err != nil {
		return nil, fmt.Errorf("river client: %w", err)
	}

	return &Client{inner: inner}, nil
}

// QueueDefault is River's default queue name.
const QueueDefault = river.QueueDefault

// Insert enqueues a job on st so it commits or rolls back with the surrounding write.
func (c *Client) Insert(ctx context.Context, st *store.Store, args JobArgs, opts *InsertOpts) error {
	_, err := c.InsertID(ctx, st, args, opts)
	return err
}

// InsertID enqueues a job on st and returns the River job ID.
func (c *Client) InsertID(ctx context.Context, st *store.Store, args JobArgs, opts *InsertOpts) (int64, error) {
	tx, err := st.RequireTx()
	if err != nil {
		return 0, err
	}

	res, err := c.inner.InsertTx(ctx, tx, args, opts)
	if err != nil {
		return 0, fmt.Errorf("insert job: %w", err)
	}

	return res.Job.ID, nil
}

// Cancel cancels a job on st. A job that has already finished is left unchanged.
func (c *Client) Cancel(ctx context.Context, st *store.Store, id int64) error {
	tx, err := st.RequireTx()
	if err != nil {
		return err
	}

	if _, err := c.inner.JobCancelTx(ctx, tx, id); err != nil {
		return fmt.Errorf("cancel job: %w", err)
	}

	return nil
}

// Start begins working jobs.
func (c *Client) Start(ctx context.Context) error {
	if err := c.inner.Start(ctx); err != nil {
		return fmt.Errorf("start river: %w", err)
	}

	return nil
}

// Stop waits for in-flight jobs to finish.
func (c *Client) Stop(ctx context.Context) error {
	if err := c.inner.Stop(ctx); err != nil {
		return fmt.Errorf("stop river: %w", err)
	}

	return nil
}

// AgentInsertOpts puts the job on the agent queue. A thread may have more
// than one job; the worker skips a thread that is no longer queued.
func AgentInsertOpts() *InsertOpts {
	return &InsertOpts{
		Queue: QueueAgent,
	}
}

// EmbedInsertOpts puts an embedding job on the embed queue.
func EmbedInsertOpts() *InsertOpts {
	return &InsertOpts{
		Queue: QueueEmbed,
	}
}

// ReembedInsertOpts puts the re-embed job on the embed queue and keeps at most
// one pending or running copy.
func ReembedInsertOpts() *InsertOpts {
	return &InsertOpts{
		Queue:      QueueEmbed,
		UniqueOpts: river.UniqueOpts{},
	}
}

// ExecuteInsertOpts puts an approved-call job on the execute queue so calls
// in one plan can run together. Unique args keep a second enqueue of the same
// call from starting another run. MaxAttempts stays above 1 so a crash after
// the call is marked executing can be recovered as unknown.
func ExecuteInsertOpts() *InsertOpts {
	return &InsertOpts{
		Queue:      QueueExecute,
		UniqueOpts: river.UniqueOpts{ByArgs: true},
	}
}

// JobSnooze delays a running job by d.
func JobSnooze(d time.Duration) error {
	if d <= 0 {
		d = time.Minute
	}

	return river.JobSnooze(d)
}

// PauseQueue stops fetching jobs from queue.
func (c *Client) PauseQueue(ctx context.Context, queue string) error {
	if err := c.inner.QueuePause(ctx, queue, nil); err != nil {
		return fmt.Errorf("pause queue %s: %w", queue, err)
	}

	return nil
}

// ResumeQueue starts fetching jobs from queue again.
func (c *Client) ResumeQueue(ctx context.Context, queue string) error {
	if err := c.inner.QueueResume(ctx, queue, nil); err != nil {
		return fmt.Errorf("resume queue %s: %w", queue, err)
	}

	return nil
}

// SyncQueue pauses queue when ready returns an error, and resumes it otherwise.
func SyncQueue(ctx context.Context, client *Client, queue string, ready func() error) error {
	if client == nil {
		return nil
	}

	if ready != nil && ready() != nil {
		return client.PauseQueue(ctx, queue)
	}

	return client.ResumeQueue(ctx, queue)
}

// HoldQueue keeps queue paused while ready returns an error.
func HoldQueue(ctx context.Context, client *Client, queue string, every time.Duration, ready func() error) {
	if every <= 0 {
		every = 2 * time.Second
	}

	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := SyncQueue(ctx, client, queue, ready); err != nil {
					slog.Warn("sync job queue", "queue", queue, "err", err)
				}
			}
		}
	}()
}

// FollowupInsertOpts schedules a follow-up fire on the default queue.
func FollowupInsertOpts(at time.Time) *InsertOpts {
	return &InsertOpts{
		ScheduledAt: at,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

// SummarizeInsertOpts enqueues a thread summary job on the default queue.
func SummarizeInsertOpts() *InsertOpts {
	return &InsertOpts{
		UniqueOpts: river.UniqueOpts{ByArgs: true},
	}
}

// SummarizeRefineInsertOpts schedules a refined summary on the default queue.
func SummarizeRefineInsertOpts(at time.Time) *InsertOpts {
	return &InsertOpts{
		ScheduledAt: at,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

// UniqueByKind returns insert options that keep at most one pending or running
// job of this kind.
func UniqueByKind() *InsertOpts {
	return &InsertOpts{
		UniqueOpts: river.UniqueOpts{},
	}
}

// UIHandler starts the River UI and returns an http.Handler mounted at prefix.
func (c *Client) UIHandler(ctx context.Context, logger *slog.Logger, prefix string) (http.Handler, error) {
	if logger == nil {
		logger = slog.Default()
	}

	handler, err := riverui.NewHandler(&riverui.HandlerOpts{
		Endpoints: riverui.NewEndpoints(c.inner, nil),
		Logger:    logger,
		Prefix:    prefix,
	})
	if err != nil {
		return nil, fmt.Errorf("river ui: %w", err)
	}

	if err := handler.Start(ctx); err != nil {
		return nil, fmt.Errorf("start river ui: %w", err)
	}

	return handler, nil
}
