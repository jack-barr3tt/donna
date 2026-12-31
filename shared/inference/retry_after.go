package inference

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/openai/openai-go/v4"
)

// RetryAfterError wraps a retriable inference error with a provider-suggested delay.
type RetryAfterError struct {
	After time.Duration
	err   error
}

func (e *RetryAfterError) Error() string {
	if e == nil || e.err == nil {
		return ""
	}

	return e.err.Error()
}

func (e *RetryAfterError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.err
}

func withRetryAfter(err error, resp *http.Response) error {
	if err == nil {
		return nil
	}

	after := retryAfter(resp)
	if after <= 0 {
		return err
	}

	return &RetryAfterError{After: after, err: err}
}

func retryAfter(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}

	raw := resp.Header.Get("Retry-After")
	if raw == "" {
		return 0
	}

	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}

	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}

	return 0
}

func transientHTTPStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, 529:
		return true
	default:
		return false
	}
}

func unavailableFromAPI(apiErr *openai.Error) error {
	msg := apiErr.Message
	if msg == "" {
		msg = fmt.Sprintf("%d", apiErr.StatusCode)
	}

	return withRetryAfter(fmt.Errorf("%w: %s", ErrUnavailable, msg), apiErr.Response)
}
