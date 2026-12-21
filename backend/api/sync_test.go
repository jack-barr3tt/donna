package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

func TestSyncAPIPushAndPull(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)
	_, key, err := store.Create(ctx, "phone")
	require.NoError(t, err)

	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, capSvc)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	capSvc.SetJobs(client)
	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, capSvc)
	syncsvc.RegisterAttachments(reg)
	syncService := syncsvc.New(pool, reg, 2, 500)

	app := api.NewApp()
	app.Use(auth.Middleware(store))
	api.RegisterHandlers(app, api.NewServer(capSvc, store, syncService, nil))

	unauth := request(t, app, http.MethodPost, "/sync/push", "", map[string]any{"ops": []any{}})
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	id := uuid.New()
	opID := uuid.New()
	body := map[string]any{
		"ops": []map[string]any{{
			"op_id":       opID.String(),
			"type":        "capture.create",
			"client_time": time.Now().UTC().Format(time.RFC3339),
			"payload": map[string]any{
				"id":          id.String(),
				"source":      "text",
				"body":        "buy oat milk",
				"captured_at": time.Now().UTC().Format(time.RFC3339),
				"captured_tz": "Europe/London",
			},
		}},
	}
	first := request(t, app, http.MethodPost, "/sync/push", "Bearer "+key, body)
	assert.Equal(t, http.StatusOK, first.StatusCode, first.Body)
	var push api.SyncPushResponse
	require.NoError(t, json.Unmarshal([]byte(first.Body), &push))
	require.Len(t, push.Results, 1)
	assert.Equal(t, api.SyncOpResultStatusApplied, push.Results[0].Status)

	tooBig := request(t, app, http.MethodPost, "/sync/push", "Bearer "+key, map[string]any{
		"ops": []map[string]any{
			{"op_id": uuid.NewString(), "type": "capture.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
			{"op_id": uuid.NewString(), "type": "capture.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
			{"op_id": uuid.NewString(), "type": "capture.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
		},
	})
	assert.Equal(t, http.StatusBadRequest, tooBig.StatusCode, tooBig.Body)

	pull := request(t, app, http.MethodGet, "/sync/pull?since=0&limit=10", "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, pull.StatusCode, pull.Body)
	var page api.SyncPullResponse
	require.NoError(t, json.Unmarshal([]byte(pull.Body), &page))
	require.NotEmpty(t, page.Records)
	rec, err := page.Records[0].AsCaptureSyncRecord()
	require.NoError(t, err)
	assert.Equal(t, api.CaptureSyncRecordTypeCapture, rec.Type)
	assert.Equal(t, id, uuid.UUID(rec.Id))
}
