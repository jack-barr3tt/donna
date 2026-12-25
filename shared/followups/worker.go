package followups

import (
	"context"

	"github.com/jack-barr3tt/donna/shared/jobs"
)

// Worker fires scheduled follow-ups.
type Worker struct {
	jobs.WorkerDefaults[jobs.FollowupArgs]
	svc *Service
}

// NewWorker returns a follow-up fire worker.
func NewWorker(svc *Service) *Worker {
	return &Worker{svc: svc}
}

// Work implements jobs.Worker.
func (w *Worker) Work(ctx context.Context, job *jobs.Job[jobs.FollowupArgs]) error {
	return w.svc.Fire(ctx, job.Args.FollowupID)
}

// AddWorker registers the follow-up fire worker.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, NewWorker(svc))
}
