package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/jobs"
	syncsvc "github.com/jack-barr3tt/donna/shared/sync"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestSyncAPIPushAndPull(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)

	threadSvc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	threadSvc.SetJobs(client)

	reg := syncsvc.NewRegistry()
	syncsvc.RegisterThreads(reg, threadSvc)
	syncsvc.RegisterAttachments(reg)
	syncService := syncsvc.New(pool, reg, 2, 500)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	api.RegisterHandlers(app, api.NewServer(threadSvc, store, syncService, nil))

	unauth := request(t, app, http.MethodPost, "/api/sync/push", "", map[string]any{"ops": []any{}})
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	id := uuid.New()
	opID := uuid.New()
	body := map[string]any{
		"ops": []map[string]any{{
			"op_id":       opID.String(),
			"type":        "thread.create",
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
	first := request(t, app, http.MethodPost, "/api/sync/push", "Bearer "+key, body)
	assert.Equal(t, http.StatusOK, first.StatusCode, first.Body)

	var push apitypes.SyncPushResponse
	require.NoError(t, json.Unmarshal([]byte(first.Body), &push))
	require.Len(t, push.Results, 1)
	assert.Equal(t, apitypes.SyncOpResultStatusApplied, push.Results[0].Status)

	tooBig := request(t, app, http.MethodPost, "/api/sync/push", "Bearer "+key, map[string]any{
		"ops": []map[string]any{
			{"op_id": uuid.NewString(), "type": "thread.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
			{"op_id": uuid.NewString(), "type": "thread.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
			{"op_id": uuid.NewString(), "type": "thread.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
		},
	})
	assert.Equal(t, http.StatusBadRequest, tooBig.StatusCode, tooBig.Body)

	pull := request(t, app, http.MethodGet, "/api/sync/pull?since=0&limit=10", "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, pull.StatusCode, pull.Body)

	var page apitypes.SyncPullResponse
	require.NoError(t, json.Unmarshal([]byte(pull.Body), &page))
	require.NotEmpty(t, page.Records)
	rec, err := page.Records[0].AsThreadSyncRecord()
	require.NoError(t, err)
	assert.Equal(t, apitypes.ThreadSyncRecordTypeThread, rec.Type)
	assert.Equal(t, id, uuid.UUID(rec.Id))
}
