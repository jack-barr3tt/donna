package memory

import (
	"context"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

// EmbedWorker embeds one memory.
type EmbedWorker struct {
	jobs.WorkerDefaults[EmbedArgs]
	svc *Service
}

// Work implements jobs.Worker.
func (w *EmbedWorker) Work(ctx context.Context, job *jobs.Job[EmbedArgs]) error {
	return jobs.SnoozeIfUnavailable(job, w.svc.EmbedMemory(ctx, job.Args.MemoryID))
}

// ReembedWorker re-embeds memories in batches.
type ReembedWorker struct {
	jobs.WorkerDefaults[ReembedArgs]
	svc *Service
}

// Work implements jobs.Worker.
func (w *ReembedWorker) Work(ctx context.Context, job *jobs.Job[ReembedArgs]) error {
	return jobs.SnoozeIfUnavailable(job, w.svc.Reembed(ctx))
}

// AddWorker registers the embedding workers.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, &EmbedWorker{svc: svc})
	jobs.AddWorker(workers, &ReembedWorker{svc: svc})
}
