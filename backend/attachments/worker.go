package attachments

import (
	"context"
	"time"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

// RetentionArgs is the daily attachment retention job.
type RetentionArgs struct{}

// Kind implements jobs.JobArgs.
func (RetentionArgs) Kind() string { return "attachment_retention" }

// RetentionWorker deletes expired attachment files.
type RetentionWorker struct {
	jobs.WorkerDefaults[RetentionArgs]
	svc *Service
}

// Work implements jobs.Worker.
func (w *RetentionWorker) Work(ctx context.Context, _ *jobs.Job[RetentionArgs]) error {
	return w.svc.Purge(ctx)
}

// AddWorker registers the retention worker.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, &RetentionWorker{svc: svc})
}

// PeriodicJob returns the daily retention schedule.
func PeriodicJob() *jobs.PeriodicJob {
	return jobs.NewPeriodicJob(
		jobs.PeriodicInterval(24*time.Hour),
		func() (jobs.JobArgs, *jobs.InsertOpts) {
			return RetentionArgs{}, jobs.UniqueByKind()
		},
		&jobs.PeriodicJobOpts{ID: "attachment_retention", RunOnStart: true},
	)
}
