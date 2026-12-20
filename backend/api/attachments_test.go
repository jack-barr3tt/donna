package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

func TestAttachmentUploadDownloadAndPull(t *testing.T) {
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

	attSvc, err := attachments.New(pool, capSvc, attachments.Options{
		Store:      attachments.NewMemoryStore(),
		MaxBytes:   1 << 20,
		CopyBuffer: 64,
	})
	if err != nil {
		t.Fatal(err)
	}

	reg := syncsvc.NewRegistry()
	syncsvc.RegisterCaptures(reg, capSvc)
	syncsvc.RegisterAttachments(reg)
	syncService := syncsvc.New(pool, reg, 100, 500)

	app := api.NewAppWithBodyLimit(1 << 20)
	app.Use(auth.Middleware(store))
	api.RegisterHandlers(app, api.NewServer(capSvc, store, syncService, attSvc))

	captureID := uuid.New()
	attID := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "image", ContentType: "image/png",
		}},
	}); err != nil {
		t.Fatal(err)
	}

	payload := testPNG(t)
	put := putAttachment(t, app, attID, captureID, key, "image/png", payload)
	if put.StatusCode != http.StatusOK {
		t.Fatalf("put = %d %s", put.StatusCode, put.Body)
	}
	again := putAttachment(t, app, attID, captureID, key, "image/png", payload)
	if again.StatusCode != http.StatusOK {
		t.Fatalf("reput = %d %s", again.StatusCode, again.Body)
	}
	conflict := putAttachment(t, app, attID, captureID, key, "image/png", []byte("different"))
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("conflict = %d %s", conflict.StatusCode, conflict.Body)
	}

	got := getAttachment(t, app, attID, key)
	if got.StatusCode != http.StatusOK {
		t.Fatalf("get = %d %s", got.StatusCode, got.Body)
	}
	if !bytes.Equal([]byte(got.Body), payload) {
		t.Fatalf("download mismatch")
	}

	cap, err := capSvc.Get(ctx, captureID)
	if err != nil {
		t.Fatal(err)
	}
	if cap.Status != captures.StatusQueued {
		t.Fatalf("status = %s", cap.Status)
	}

	pull := request(t, app, http.MethodGet, "/sync/pull?since=0&limit=50", "Bearer "+key, nil)
	if pull.StatusCode != http.StatusOK {
		t.Fatalf("pull = %d %s", pull.StatusCode, pull.Body)
	}
	var page api.SyncPullResponse
	if err := json.Unmarshal([]byte(pull.Body), &page); err != nil {
		t.Fatal(err)
	}
	var sawAttachment bool
	for _, rec := range page.Records {
		att, err := rec.AsAttachmentSyncRecord()
		if err != nil || att.Type != api.Attachment {
			continue
		}
		if uuid.UUID(att.Id) == attID {
			sawAttachment = true
			if att.UploadedAt == nil {
				t.Fatal("pulled attachment missing uploaded_at")
			}
		}
	}
	if !sawAttachment {
		t.Fatal("pull missing attachment record")
	}

	missing := getAttachment(t, app, uuid.New(), key)
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing get = %d", missing.StatusCode)
	}
}

func putAttachment(t *testing.T, app *fiber.App, id, captureID uuid.UUID, key, contentType string, body []byte) result {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/attachments/"+id.String(), bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Capture-Id", captureID.String())
	return doReq(t, app, req)
}

func getAttachment(t *testing.T, app *fiber.App, id uuid.UUID, key string) result {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/attachments/"+id.String(), nil)
	req.Header.Set("Authorization", "Bearer "+key)
	return doReq(t, app, req)
}

func doReq(t *testing.T, app *fiber.App, req *http.Request) result {
	t.Helper()
	resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return result{StatusCode: resp.StatusCode, Body: string(body)}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
