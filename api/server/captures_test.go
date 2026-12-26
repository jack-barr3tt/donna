package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jackc/pgx/v5/pgxpool"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

const testJWTSecret = "test-jwt-secret-value-32-bytes!!"
const testPassword = "correct-horse"

func testAccount(t *testing.T, pool *pgxpool.Pool) (*auth.Service, string) {
	t.Helper()

	svc, err := auth.New(pool, testJWTSecret)
	require.NoError(t, err)
	tokens, err := svc.Setup(context.Background(), testPassword)
	require.NoError(t, err)

	return svc, tokens.AccessToken
}

func TestCaptureAPIAuthAndIdempotency(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, key := testAccount(t, pool)

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetAuth(store)
	srv.SetDatabase(pool)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusOK, request(t, app, http.MethodGet, "/api/health", "", nil).StatusCode)
	unauth := request(t, app, http.MethodPost, "/api/captures", "", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)
	assertErrorJSON(t, unauth.Body, "unauthorized")
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/captures", "Bearer dn_device_api_key", nil).StatusCode)

	id := uuid.New()
	body := map[string]any{
		"id":          id.String(),
		"source":      "text",
		"body":        "call the dentist",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "Europe/London",
	}
	first := request(t, app, http.MethodPost, "/api/captures", "Bearer "+key, body)
	assert.Equal(t, http.StatusCreated, first.StatusCode, first.Body)

	var created apitypes.CaptureID
	require.NoError(t, json.Unmarshal([]byte(first.Body), &created))
	assert.Equal(t, id, uuid.UUID(created.Id))
	second := request(t, app, http.MethodPost, "/api/captures", "Bearer "+key, body)
	assert.Equal(t, http.StatusOK, second.StatusCode, second.Body)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, id).Scan(&n))
	assert.Equal(t, 1, n)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'capture_id' = $1`, id.String()).Scan(&n))
	assert.Equal(t, 1, n)

	got := request(t, app, http.MethodGet, "/api/captures/"+id.String(), "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	missing := request(t, app, http.MethodGet, "/api/captures/"+uuid.NewString(), "Bearer "+key, nil)
	assert.Equal(t, http.StatusNotFound, missing.StatusCode, missing.Body)
	assertErrorJSON(t, missing.Body, "capture not found")

	badID := request(t, app, http.MethodGet, "/api/captures/not-a-uuid", "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, badID.StatusCode, badID.Body)

	var badBody apitypes.Error
	require.NoError(t, json.Unmarshal([]byte(badID.Body), &badBody), badID.Body)
	assert.NotEmpty(t, badBody.Error)

	login := request(t, app, http.MethodPost, "/api/auth/login", "", map[string]any{"password": testPassword})
	require.Equal(t, http.StatusOK, login.StatusCode, login.Body)

	var tokens apitypes.TokenResponse
	require.NoError(t, json.Unmarshal([]byte(login.Body), &tokens))
	logout := request(t, app, http.MethodPost, "/api/auth/logout", "", map[string]any{"refresh_token": tokens.RefreshToken})
	assert.Equal(t, http.StatusNoContent, logout.StatusCode, logout.Body)
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/captures/"+id.String(), "Bearer "+tokens.AccessToken, nil).StatusCode)
}

func TestListCapturesDateFilter(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers)
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	api.RegisterHandlers(app, api.NewServer(svc, store, nil, nil))

	oldID := uuid.New()
	newID := uuid.New()
	oldAt := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	newAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for _, item := range []struct {
		id   uuid.UUID
		at   time.Time
		body string
	}{
		{oldID, oldAt, "older note"},
		{newID, newAt, "newer note"},
	} {
		created := request(t, app, http.MethodPost, "/api/captures", "Bearer "+key, map[string]any{
			"id":          item.id.String(),
			"source":      "text",
			"body":        item.body,
			"captured_at": item.at.Format(time.RFC3339),
			"captured_tz": "Europe/London",
		})
		assert.Equal(t, http.StatusCreated, created.StatusCode, created.Body)
	}

	since := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	until := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	listed := request(t, app, http.MethodGet, "/api/captures?since="+since+"&until="+until, "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)

	var got []apitypes.Capture
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &got))
	require.Len(t, got, 1)
	assert.Equal(t, newID, uuid.UUID(got[0].Id))
	assert.Empty(t, got[0].Rounds)

	all := request(t, app, http.MethodGet, "/api/captures", "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, all.StatusCode, all.Body)
	require.NoError(t, json.Unmarshal([]byte(all.Body), &got))
	require.Len(t, got, 2)
	assert.Equal(t, oldID, uuid.UUID(got[0].Id))
	assert.Equal(t, newID, uuid.UUID(got[1].Id))
	assert.Empty(t, got[0].Rounds)

	bad := request(t, app, http.MethodGet, "/api/captures?since="+until+"&until="+since, "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode, bad.Body)
}

type result struct {
	StatusCode int
	Body       string
}

func request(t *testing.T, app *fiber.App, method, path, authz string, payload any) result {
	t.Helper()

	var rdr io.Reader

	if payload != nil {
		b, err := json.Marshal(payload)
		require.NoError(t, err)

		rdr = bytes.NewReader(b)
	}

	req := httptest.NewRequest(method, path, rdr)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if authz != "" {
		req.Header.Set("Authorization", authz)
	}

	resp, err := app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, resp.Body.Close())
	})

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return result{StatusCode: resp.StatusCode, Body: string(body)}
}

func assertErrorJSON(t *testing.T, body, want string) {
	t.Helper()

	var payload apitypes.Error
	require.NoError(t, json.Unmarshal([]byte(body), &payload), body)
	assert.Equal(t, want, payload.Error)
}
