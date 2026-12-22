package captures

import (
	"context"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

// noopWorker lets tests construct a River client that can insert triage jobs
// without running the real pipeline.
type noopWorker struct {
	jobs.WorkerDefaults[TriageArgs]
}

func (noopWorker) Work(context.Context, *jobs.Job[TriageArgs]) error { return nil }

// AddWorker registers a no-op triage worker. Production uses triage.AddWorker.
func AddWorker(workers *jobs.Workers) {
	jobs.AddWorker(workers, noopWorker{})
}
