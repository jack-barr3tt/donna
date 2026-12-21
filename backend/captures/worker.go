package captures

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

// TriageArgs is the River job that triages one capture.
type TriageArgs struct {
	CaptureID uuid.UUID `json:"capture_id"`
}

// Kind implements jobs.JobArgs.
func (TriageArgs) Kind() string { return "triage" }

// PlaceholderWorker logs and marks the capture no_action until ticket 017.
type PlaceholderWorker struct {
	jobs.WorkerDefaults[TriageArgs]
	svc *Service
}

// NewPlaceholderWorker returns the stand-in triage worker.
func NewPlaceholderWorker(svc *Service) *PlaceholderWorker {
	return &PlaceholderWorker{svc: svc}
}

// Work implements jobs.Worker.
func (w *PlaceholderWorker) Work(ctx context.Context, job *jobs.Job[TriageArgs]) error {
	id := job.Args.CaptureID
	slog.Info("triage placeholder", "capture_id", id)

	cap, err := w.svc.Get(ctx, id)
	if err != nil {
		return err
	}
	if cap.Status == StatusQueued {
		if err := w.svc.Transition(ctx, id, StatusTriaging, nil); err != nil {
			return err
		}
	} else if cap.Status != StatusTriaging {
		return nil
	}

	reason := placeholderReason
	if err := w.svc.Transition(ctx, id, StatusNoAction, &reason); err != nil {
		return fmt.Errorf("placeholder triage: %w", err)
	}
	return nil
}

// AddWorker registers the placeholder triage worker.
func AddWorker(workers *jobs.Workers, svc *Service) {
	jobs.AddWorker(workers, NewPlaceholderWorker(svc))
}
