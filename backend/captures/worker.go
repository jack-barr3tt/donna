package captures

import (
	"context"

	"github.com/jack-barr3tt/donna/backend/jobs"
)

// noopWorker lets tests construct a River client that can insert agent jobs
// without running the real agent.
type noopWorker struct {
	jobs.WorkerDefaults[jobs.AgentArgs]
}

func (noopWorker) Work(context.Context, *jobs.Job[jobs.AgentArgs]) error { return nil }

// AddWorker registers a no-op agent worker. Production uses agent.AddWorker.
func AddWorker(workers *jobs.Workers) {
	jobs.AddWorker(workers, noopWorker{})
}
