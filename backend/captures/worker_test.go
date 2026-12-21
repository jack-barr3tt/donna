package captures_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

func TestPlaceholderTriageSnoozesWhenChatUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"invalid api key","type":"invalid_request_error"}}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	chat, err := inference.NewChat(inference.ChatConfig{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-test",
		Timeout: time.Second,
	}, "")
	require.NoError(t, err)

	pool := testdb.Open(t)
	ctx := context.Background()
	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorkerWithChat(workers, svc, chat, func() string { return "gpt-test" })
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		assert.NoError(t, client.Stop(stopCtx))
	})

	id := uuid.New()
	_, _, err = svc.Create(ctx, captures.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       "call the dentist",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)

	deadline := time.Now().Add(10 * time.Second)
	for {
		var state string
		var attempt int
		err := pool.QueryRow(ctx, `SELECT state, attempt FROM river.river_job WHERE args->>'capture_id' = $1`, id.String()).Scan(&state, &attempt)
		require.NoError(t, err)
		if state == "scheduled" {
			assert.Equal(t, 0, attempt)
			cap, err := svc.Get(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, captures.StatusQueued, cap.Status)
			return
		}
		require.NotEqual(t, "retryable", state)
		require.NotEqual(t, "discarded", state)
		require.NotEqual(t, "completed", state)
		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
