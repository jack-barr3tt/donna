package summaries

import (
	"context"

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

// AddWorker registers summary workers.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, &Worker{svc: svc})
}
