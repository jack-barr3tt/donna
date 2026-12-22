package triage

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

// Worker runs triage jobs on the triage queue.
type Worker struct {
	jobs.WorkerDefaults[captures.TriageArgs]
	pipeline *Pipeline
	captures *captures.Service
	chat     ChatFunc
	model    func() string
}

// NewWorker returns a triage worker.
func NewWorker(pipeline *Pipeline, svc *captures.Service, chat ChatFunc, model func() string) *Worker {
	return &Worker{pipeline: pipeline, captures: svc, chat: chat, model: model}
}

// Work implements jobs.Worker.
func (w *Worker) Work(ctx context.Context, job *jobs.Job[captures.TriageArgs]) error {
	id := job.Args.CaptureID
	model := ""
	if w.model != nil {
		model = w.model()
	}
	slog.Info("triage", "capture_id", id, "model", model)

	chat := w.chatClient()
	if chat == nil {
		return jobs.SnoozeIfUnavailable(job, fmt.Errorf("%w: chat client is not configured", inference.ErrUnavailable))
	}
	if err := chat.Probe(ctx); err != nil {
		return jobs.SnoozeIfUnavailable(job, err)
	}

	cap, err := w.captures.Get(ctx, id)
	if err != nil {
		return err
	}
	if cap.Status == captures.StatusQueued {
		if err := w.captures.Transition(ctx, id, captures.StatusTriaging, nil); err != nil {
			return err
		}
	} else if cap.Status != captures.StatusTriaging {
		return nil
	}

	if err := w.pipeline.Run(ctx, id); err != nil {
		return jobs.SnoozeIfUnavailable(job, err)
	}
	return nil
}

func (w *Worker) chatClient() inference.Chat {
	if w.chat == nil {
		return nil
	}
	return w.chat()
}

// AddWorker registers the triage worker.
func AddWorker(workers *jobs.Workers, pipeline *Pipeline, svc *captures.Service, chat ChatFunc, model func() string) {
	jobs.AddWorker(workers, NewWorker(pipeline, svc, chat, model))
}
