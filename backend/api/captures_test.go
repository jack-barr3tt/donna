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

	"github.com/jack-barr3tt/donna/backend/api"
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

func TestCaptureAPIAuthAndIdempotency(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)
	_, key, err := store.Create(ctx, "phone")
	if err != nil {
		t.Fatal(err)
	}

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, svc)
	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetDatabase(pool)
	api.RegisterHandlers(app, srv)

	if status := request(t, app, http.MethodGet, "/health", "", nil).StatusCode; status != http.StatusOK {
		t.Fatalf("health = %d", status)
	}
	unauth := request(t, app, http.MethodPost, "/captures", "", map[string]any{})
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth create = %d", unauth.StatusCode)
	}
	assertErrorJSON(t, unauth.Body, "unauthorized")

	id := uuid.New()
	body := map[string]any{
		"id":          id.String(),
		"source":      "text",
		"body":        "call the dentist",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "Europe/London",
	}
	first := request(t, app, http.MethodPost, "/captures", "Bearer "+key, body)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("first create = %d %s", first.StatusCode, first.Body)
	}
	second := request(t, app, http.MethodPost, "/captures", "Bearer "+key, body)
	if second.StatusCode != http.StatusOK {
		t.Fatalf("second create = %d %s", second.StatusCode, second.Body)
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM captures WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("captures = %d", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE args->>'capture_id' = $1`, id.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("jobs = %d", n)
	}

	got := request(t, app, http.MethodGet, "/captures/"+id.String(), "Bearer "+key, nil)
	if got.StatusCode != http.StatusOK {
		t.Fatalf("get = %d %s", got.StatusCode, got.Body)
	}

	missing := request(t, app, http.MethodGet, "/captures/"+uuid.NewString(), "Bearer "+key, nil)
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing get = %d %s", missing.StatusCode, missing.Body)
	}
	assertErrorJSON(t, missing.Body, "capture not found")

	badID := request(t, app, http.MethodGet, "/captures/not-a-uuid", "Bearer "+key, nil)
	if badID.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad id = %d %s", badID.StatusCode, badID.Body)
	}
	var badBody api.Error
	if err := json.Unmarshal([]byte(badID.Body), &badBody); err != nil {
		t.Fatalf("bad id body: %v %s", err, badID.Body)
	}
	if badBody.Error == "" {
		t.Fatalf("bad id error empty: %s", badID.Body)
	}

	if _, err := store.Revoke(ctx, uuid.Nil, "phone"); err != nil {
		t.Fatal(err)
	}
	if status := request(t, app, http.MethodGet, "/captures/"+id.String(), "Bearer "+key, nil).StatusCode; status != http.StatusUnauthorized {
		t.Fatalf("revoked get = %d", status)
	}
}

func TestListCapturesDateFilter(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store := auth.NewStore(pool)
	_, key, err := store.Create(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}

	svc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, svc)
	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store))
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
		created := request(t, app, http.MethodPost, "/captures", "Bearer "+key, map[string]any{
			"id":          item.id.String(),
			"source":      "text",
			"body":        item.body,
			"captured_at": item.at.Format(time.RFC3339),
			"captured_tz": "Europe/London",
		})
		if created.StatusCode != http.StatusCreated {
			t.Fatalf("create %s = %d %s", item.body, created.StatusCode, created.Body)
		}
	}

	since := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	until := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	listed := request(t, app, http.MethodGet, "/captures?since="+since+"&until="+until, "Bearer "+key, nil)
	if listed.StatusCode != http.StatusOK {
		t.Fatalf("list = %d %s", listed.StatusCode, listed.Body)
	}
	var got []api.Capture
	if err := json.Unmarshal([]byte(listed.Body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Id != newID {
		t.Fatalf("filtered = %+v", got)
	}

	all := request(t, app, http.MethodGet, "/captures", "Bearer "+key, nil)
	if all.StatusCode != http.StatusOK {
		t.Fatalf("list all = %d %s", all.StatusCode, all.Body)
	}
	if err := json.Unmarshal([]byte(all.Body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Id != oldID || got[1].Id != newID {
		t.Fatalf("all = %+v", got)
	}

	bad := request(t, app, http.MethodGet, "/captures?since="+until+"&until="+since, "Bearer "+key, nil)
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad window = %d %s", bad.StatusCode, bad.Body)
	}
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
		if err != nil {
			t.Fatal(err)
		}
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

func assertErrorJSON(t *testing.T, body, want string) {
	t.Helper()
	var payload api.Error
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("error body: %v %s", err, body)
	}
	if payload.Error != want {
		t.Fatalf("error = %q, want %q", payload.Error, want)
	}
}
