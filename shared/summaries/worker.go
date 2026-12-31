package summaries

import (
	"context"
	"time"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
)

// Worker writes thread summaries.
type Worker struct {
	jobs.WorkerDefaults[jobs.SummarizeThreadArgs]
	svc *Service
}

// Work implements jobs.Worker.
func (w *Worker) Work(ctx context.Context, job *jobs.Job[jobs.SummarizeThreadArgs]) error {
	if !w.svc.enabled {
		return nil
	}

	chat := w.svc.chatClient()
	if chat == nil {
		return jobs.SnoozeIfUnavailable(job, inference.ErrUnavailable)
	}

	if err := chat.Probe(ctx); err != nil {
		return jobs.SnoozeIfUnavailable(job, err)
	}

	if job.Args.Stage == "refined" {
		cap, err := w.svc.threads.Get(ctx, job.Args.ThreadID)
		if err != nil {
			return err
		}

		if delay := w.svc.RefineDelay(cap); delay > 0 {
			return jobs.JobSnooze(delay)
		}
	}

	if err := w.svc.Summarize(ctx, job.Args.ThreadID, job.Args.Stage); err != nil {
		return jobs.SnoozeIfUnavailable(job, err)
	}

	return nil
}

// BackfillWorker enqueues missing initial summaries.
type BackfillWorker struct {
	jobs.WorkerDefaults[jobs.SummarizeBackfillArgs]
	svc *Service
}

// Work implements jobs.Worker.
func (w *BackfillWorker) Work(ctx context.Context, _ *jobs.Job[jobs.SummarizeBackfillArgs]) error {
	return w.svc.Backfill(ctx)
}

// AddWorker registers summary workers.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, &Worker{svc: svc})
	jobs.AddWorker(workers, &BackfillWorker{svc: svc})
}

// PeriodicJob returns the backfill schedule.
func PeriodicJob() *jobs.PeriodicJob {
	return jobs.NewPeriodicJob(
		jobs.PeriodicInterval(24*time.Hour),
		func() (jobs.JobArgs, *jobs.InsertOpts) {
			return jobs.SummarizeBackfillArgs{}, jobs.UniqueByKind()
		},
		&jobs.PeriodicJobOpts{ID: "summarize_backfill", RunOnStart: true},
	)
}
