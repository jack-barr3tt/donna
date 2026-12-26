package api_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestAttachmentUploadDownload(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, key := testAccount(t, pool)

	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	capSvc.SetJobs(client)

	attSvc, err := attachments.New(pool, capSvc, attachments.Options{
		Store:      attachments.NewTestStore(t),
		MaxBytes:   1 << 20,
		CopyBuffer: 64,
	})
	require.NoError(t, err)

	app := api.NewAppWithBodyLimit(1 << 20)
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	api.RegisterHandlers(app, api.NewServer(capSvc, store, nil, attSvc))

	captureID := uuid.New()
	attID := uuid.New()
	_, _, err = capSvc.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "image", ContentType: "image/png",
		}},
	})
	require.NoError(t, err)

	payload := testPNG(t)
	put := putAttachment(t, app, attID, captureID, key, "image/png", payload)
	assert.Equal(t, http.StatusOK, put.StatusCode, put.Body)
	again := putAttachment(t, app, attID, captureID, key, "image/png", payload)
	assert.Equal(t, http.StatusOK, again.StatusCode, again.Body)
	conflict := putAttachment(t, app, attID, captureID, key, "image/png", []byte("different"))
	assert.Equal(t, http.StatusConflict, conflict.StatusCode, conflict.Body)

	got := getAttachment(t, app, attID, key)
	assert.Equal(t, http.StatusOK, got.StatusCode, got.Body)
	assert.Equal(t, payload, []byte(got.Body))

	missing := getAttachment(t, app, uuid.New(), key)
	assert.Equal(t, http.StatusNotFound, missing.StatusCode)
}

func putAttachment(t *testing.T, app *fiber.App, id, captureID uuid.UUID, key, contentType string, body []byte) result {
	t.Helper()

	req := httptest.NewRequest(http.MethodPut, "/api/attachments/"+id.String(), bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Capture-Id", captureID.String())

	return doReq(t, app, req)
}

func getAttachment(t *testing.T, app *fiber.App, id uuid.UUID, key string) result {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/attachments/"+id.String(), nil)
	req.Header.Set("Authorization", "Bearer "+key)

	return doReq(t, app, req)
}

func doReq(t *testing.T, app *fiber.App, req *http.Request) result {
	t.Helper()

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, resp.Body.Close())
	})

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return result{StatusCode: resp.StatusCode, Body: string(body)}
}

func testPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 3, 2))

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}
