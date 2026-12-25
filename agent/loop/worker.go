package agent

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
)

// Worker runs agent jobs on the agent queue.
type Worker struct {
	jobs.WorkerDefaults[jobs.AgentArgs]
	runner *Runner
	chat   ChatFunc
	model  func() string
}

// NewWorker returns an agent worker.
func NewWorker(runner *Runner, chat ChatFunc, model func() string) *Worker {
	return &Worker{runner: runner, chat: chat, model: model}
}

// Work implements jobs.Worker.
func (w *Worker) Work(ctx context.Context, job *jobs.Job[jobs.AgentArgs]) error {
	id := job.Args.CaptureID

	model := ""
	if w.model != nil {
		model = w.model()
	}

	slog.Info("agent", "capture_id", id, "model", model)

	chat := w.chatClient()
	if chat == nil {
		return jobs.SnoozeIfUnavailable(job, fmt.Errorf("%w: chat client is not configured", inference.ErrUnavailable))
	}

	if err := chat.Probe(ctx); err != nil {
		return jobs.SnoozeIfUnavailable(job, err)
	}

	if err := w.runner.Run(ctx, id, job.Args.Trigger, job.Args.UndoCallID); err != nil {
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

// AddWorker registers the agent worker.
func AddWorker(workers *jobs.Workers, runner *Runner, chat ChatFunc, model func() string) {
	jobs.AddWorker(workers, NewWorker(runner, chat, model))
}
