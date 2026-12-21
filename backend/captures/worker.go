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

// ChatProbe is the live chat availability check used before a triage job.
type ChatProbe interface {
	Probe(ctx context.Context) error
}

// PlaceholderWorker logs and marks the capture no_action until ticket 017.
type PlaceholderWorker struct {
	jobs.WorkerDefaults[TriageArgs]
	svc   *Service
	chat  ChatProbe
	model func() string
}

// NewPlaceholderWorker returns the stand-in triage worker.
func NewPlaceholderWorker(svc *Service) *PlaceholderWorker {
	return &PlaceholderWorker{svc: svc}
}

// SetChat makes the worker probe the current chat endpoint and snooze when it is down.
func (w *PlaceholderWorker) SetChat(chat ChatProbe, model func() string) {
	w.chat = chat
	w.model = model
}

// Work implements jobs.Worker.
func (w *PlaceholderWorker) Work(ctx context.Context, job *jobs.Job[TriageArgs]) error {
	id := job.Args.CaptureID
	model := ""
	if w.model != nil {
		model = w.model()
	}
	slog.Info("triage placeholder", "capture_id", id, "model", model)

	if w.chat != nil {
		if err := w.chat.Probe(ctx); err != nil {
			return jobs.SnoozeIfUnavailable(job, err)
		}
	}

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

// AddWorkerWithChat registers the placeholder worker and probes chat before each job.
func AddWorkerWithChat(workers *jobs.Workers, svc *Service, chat ChatProbe, model func() string) {
	worker := NewPlaceholderWorker(svc)
	worker.SetChat(chat, model)
	jobs.AddWorker(workers, worker)
}
