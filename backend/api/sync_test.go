package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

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
	if err != nil {
		t.Fatal(err)
	}

	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, capSvc)
	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	capSvc.SetJobs(client)
	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, capSvc)
	syncsvc.RegisterAttachments(reg)
	syncService := syncsvc.New(pool, reg, 2, 500)

	app := api.NewApp()
	app.Use(auth.Middleware(store))
	api.RegisterHandlers(app, api.NewServer(capSvc, store, syncService, nil))

	unauth := request(t, app, http.MethodPost, "/sync/push", "", map[string]any{"ops": []any{}})
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth push = %d", unauth.StatusCode)
	}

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
	if first.StatusCode != http.StatusOK {
		t.Fatalf("push = %d %s", first.StatusCode, first.Body)
	}
	var push api.SyncPushResponse
	if err := json.Unmarshal([]byte(first.Body), &push); err != nil {
		t.Fatal(err)
	}
	if len(push.Results) != 1 || push.Results[0].Status != api.SyncOpResultStatusApplied {
		t.Fatalf("push results = %+v", push.Results)
	}

	tooBig := request(t, app, http.MethodPost, "/sync/push", "Bearer "+key, map[string]any{
		"ops": []map[string]any{
			{"op_id": uuid.NewString(), "type": "capture.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
			{"op_id": uuid.NewString(), "type": "capture.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
			{"op_id": uuid.NewString(), "type": "capture.dismiss", "client_time": time.Now().UTC().Format(time.RFC3339), "payload": map[string]any{"id": id.String()}},
		},
	})
	if tooBig.StatusCode != http.StatusBadRequest {
		t.Fatalf("batch limit = %d %s", tooBig.StatusCode, tooBig.Body)
	}

	pull := request(t, app, http.MethodGet, "/sync/pull?since=0&limit=10", "Bearer "+key, nil)
	if pull.StatusCode != http.StatusOK {
		t.Fatalf("pull = %d %s", pull.StatusCode, pull.Body)
	}
	var page api.SyncPullResponse
	if err := json.Unmarshal([]byte(pull.Body), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Records) == 0 {
		t.Fatal("expected a capture record")
	}
	rec, err := page.Records[0].AsCaptureSyncRecord()
	if err != nil {
		t.Fatal(err)
	}
	if rec.Type != api.CaptureSyncRecordTypeCapture || uuid.UUID(rec.Id) != id {
		t.Fatalf("record = %+v", rec)
	}
}
