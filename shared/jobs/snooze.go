package jobs

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/jack-barr3tt/donna/shared/inference"
)

const maxUnavailableSnooze = 15 * time.Minute

// SnoozeIfUnavailable turns inference.ErrUnavailable into a River snooze with
// exponential backoff capped at 15 minutes. Other errors are returned unchanged.
func SnoozeIfUnavailable[T JobArgs](job *Job[T], err error) error {
	if err == nil {
		return nil
	}

	if !errors.Is(err, inference.ErrUnavailable) {
		return err
	}

	delay := unavailableBackoff(snoozeCount(job))

	var retryAfter *inference.RetryAfterError
	if errors.As(err, &retryAfter) && retryAfter.After > delay {
		delay = retryAfter.After
	}

	if delay > maxUnavailableSnooze {
		delay = maxUnavailableSnooze
	}

	return river.JobSnooze(delay)
}

func snoozeCount[T JobArgs](job *Job[T]) int {
	if job == nil || len(job.Metadata) == 0 {
		return 0
	}

	var meta struct {
		Snoozes int `json:"snoozes"`
	}
	if err := json.Unmarshal(job.Metadata, &meta); err != nil {
		return 0
	}

	return meta.Snoozes
}

func unavailableBackoff(snoozes int) time.Duration {
	if snoozes < 0 {
		snoozes = 0
	}

	delay := 30 * time.Second
	for i := 0; i < snoozes; i++ {
		if delay >= maxUnavailableSnooze/2 {
			return maxUnavailableSnooze
		}

		delay *= 2
	}

	if delay > maxUnavailableSnooze {
		return maxUnavailableSnooze
	}

	return delay
}
