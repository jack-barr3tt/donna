package plans

import (
	"context"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

// Worker runs approved impure calls.
type Worker struct {
	jobs.WorkerDefaults[jobs.ExecuteCallArgs]
	svc *Service
}

// NewWorker returns an execute-call worker.
func NewWorker(svc *Service) *Worker {
	return &Worker{svc: svc}
}

// Work implements jobs.Worker.
func (w *Worker) Work(ctx context.Context, job *jobs.Job[jobs.ExecuteCallArgs]) error {
	return w.svc.ExecuteCall(ctx, job.Args.CallID)
}

// AddWorker registers the execute-call worker.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, NewWorker(svc))
}
