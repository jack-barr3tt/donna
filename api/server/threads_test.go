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
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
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

func TestThreadAPIAuthAndIdempotency(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, key := testAccount(t, pool)

	svc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetAuth(store)
	srv.SetDatabase(pool)
	api.RegisterHandlers(app, srv)

	assert.Equal(t, http.StatusOK, request(t, app, http.MethodGet, "/api/health", "", nil).StatusCode)
	unauth := request(t, app, http.MethodPost, "/api/threads", "", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)
	assertErrorJSON(t, unauth.Body, "unauthorized")
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/threads", "Bearer dn_device_api_key", nil).StatusCode)

	id := uuid.New()
	body := map[string]any{
		"id":          id.String(),
		"source":      "text",
		"body":        "call the dentist",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "Europe/London",
	}
	first := request(t, app, http.MethodPost, "/api/threads", "Bearer "+key, body)
	assert.Equal(t, http.StatusCreated, first.StatusCode, first.Body)

	var created apitypes.ThreadID
	require.NoError(t, json.Unmarshal([]byte(first.Body), &created))
	assert.Equal(t, id, uuid.UUID(created.Id))
	second := request(t, app, http.MethodPost, "/api/threads", "Bearer "+key, body)
	assert.Equal(t, http.StatusOK, second.StatusCode, second.Body)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM threads WHERE id = $1`, id).Scan(&n))
	assert.Equal(t, 1, n)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE kind = 'agent' AND args->>'thread_id' = $1`, id.String()).Scan(&n))
	assert.Equal(t, 1, n)

	got := request(t, app, http.MethodGet, "/api/threads/"+id.String(), "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	missing := request(t, app, http.MethodGet, "/api/threads/"+uuid.NewString(), "Bearer "+key, nil)
	assert.Equal(t, http.StatusNotFound, missing.StatusCode, missing.Body)
	assertErrorJSON(t, missing.Body, "thread not found")

	badID := request(t, app, http.MethodGet, "/api/threads/not-a-uuid", "Bearer "+key, nil)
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
	assert.Equal(t, http.StatusUnauthorized, request(t, app, http.MethodGet, "/api/threads/"+id.String(), "Bearer "+tokens.AccessToken, nil).StatusCode)
}

func TestListThreadsDateFilter(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)

	svc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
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
		created := request(t, app, http.MethodPost, "/api/threads", "Bearer "+key, map[string]any{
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
	listed := request(t, app, http.MethodGet, "/api/threads?since="+since+"&until="+until, "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, listed.StatusCode, listed.Body)

	var got apitypes.ThreadList
	require.NoError(t, json.Unmarshal([]byte(listed.Body), &got))
	require.Len(t, got.Threads, 1)
	assert.Equal(t, 1, got.Total)
	assert.Nil(t, got.Cursor)
	assert.Equal(t, newID, uuid.UUID(got.Threads[0].Id))
	assert.NotEmpty(t, got.Threads[0].Messages)

	all := request(t, app, http.MethodGet, "/api/threads", "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, all.StatusCode, all.Body)
	require.NoError(t, json.Unmarshal([]byte(all.Body), &got))
	require.Len(t, got.Threads, 2)
	assert.Equal(t, 2, got.Total)
	assert.Nil(t, got.Cursor)
	assert.Equal(t, newID, uuid.UUID(got.Threads[0].Id))
	assert.Equal(t, oldID, uuid.UUID(got.Threads[1].Id))
	assert.NotEmpty(t, got.Threads[0].Messages)

	paged := request(t, app, http.MethodGet, "/api/threads?limit=1", "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, paged.StatusCode, paged.Body)
	require.NoError(t, json.Unmarshal([]byte(paged.Body), &got))
	require.Len(t, got.Threads, 1)
	assert.Equal(t, 2, got.Total)
	require.NotNil(t, got.Cursor)
	assert.Equal(t, newID, uuid.UUID(got.Threads[0].Id))

	next := request(t, app, http.MethodGet, "/api/threads?limit=1&cursor="+*got.Cursor, "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, next.StatusCode, next.Body)

	got = apitypes.ThreadList{}

	require.NoError(t, json.Unmarshal([]byte(next.Body), &got))
	require.Len(t, got.Threads, 1)
	assert.Equal(t, 2, got.Total)
	assert.Nil(t, got.Cursor)
	assert.Equal(t, oldID, uuid.UUID(got.Threads[0].Id))

	_, err = pool.Exec(context.Background(), `UPDATE threads SET status = 'clarifying' WHERE id = $1`, newID)
	require.NoError(t, err)

	clarifying := request(t, app, http.MethodGet, "/api/threads?status=clarifying&limit=1", "Bearer "+key, nil)
	assert.Equal(t, http.StatusOK, clarifying.StatusCode, clarifying.Body)

	got = apitypes.ThreadList{}

	require.NoError(t, json.Unmarshal([]byte(clarifying.Body), &got))
	require.Len(t, got.Threads, 1)
	assert.Equal(t, 1, got.Total)
	assert.Nil(t, got.Cursor)
	assert.Equal(t, newID, uuid.UUID(got.Threads[0].Id))

	badLimit := request(t, app, http.MethodGet, "/api/threads?limit=0", "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, badLimit.StatusCode, badLimit.Body)

	badCursor := request(t, app, http.MethodGet, "/api/threads?cursor=not-a-cursor", "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, badCursor.StatusCode, badCursor.Body)

	badStatus := request(t, app, http.MethodGet, "/api/threads?status=nope", "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, badStatus.StatusCode, badStatus.Body)

	bad := request(t, app, http.MethodGet, "/api/threads?since="+until+"&until="+since, "Bearer "+key, nil)
	assert.Equal(t, http.StatusBadRequest, bad.StatusCode, bad.Body)
}

func TestGetThreadRoundCalls(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	authStore, key := testAccount(t, pool)

	svc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(authStore, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, authStore, nil, nil)
	srv.SetPlans(plans.New(pool, svc))
	api.RegisterHandlers(app, srv)

	id := uuid.New()
	created := request(t, app, http.MethodPost, "/api/threads", "Bearer "+key, map[string]any{
		"id":          id.String(),
		"source":      "text",
		"body":        "remember the shopping list",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "Europe/London",
	})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)

	runID := uuid.New()
	messageID := uuid.New()
	planID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'agent', 'Checked memory.', now(), nextval('sync_seq'))
	`, messageID, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, outcome, summary)
		VALUES ($1, $2, $3, 1, 'thread', 'plan', 'Checked memory.')
	`, runID, id, messageID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO plans (id, run_id, message_id, thread_id, summary, status)
		VALUES ($1, $2, $3, $4, 'Checked memory.', 'finished')
	`, planID, runID, messageID, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO tool_calls (
			id, run_id, plan_id, thread_id, position, server, tool, arguments, summary, status, result
		) VALUES ($1, $2, $3, $4, 0, 'memory', 'memory_search', '{"query":"shopping list"}', 'Look up the shopping list', 'done', 'No memories found.')
	`, uuid.New(), runID, planID, id)
	require.NoError(t, err)

	got := request(t, app, http.MethodGet, "/api/threads/"+id.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var thread apitypes.Thread
	require.NoError(t, json.Unmarshal([]byte(got.Body), &thread))

	var agent *apitypes.Message

	for i := range thread.Messages {
		if thread.Messages[i].Role == apitypes.MessageRoleAgent {
			agent = &thread.Messages[i]
			break
		}
	}

	require.NotNil(t, agent)
	require.NotNil(t, agent.Calls)
	require.Len(t, *agent.Calls, 1)
	assert.Equal(t, "memory", (*agent.Calls)[0].Server)
	assert.Equal(t, "memory_search", (*agent.Calls)[0].Tool)
	assert.Equal(t, planID, uuid.UUID((*agent.Calls)[0].PlanId))
	assert.Equal(t, "done", (*agent.Calls)[0].Status)
	require.NotNil(t, (*agent.Calls)[0].Result)
	assert.Equal(t, "No memories found.", *(*agent.Calls)[0].Result)
}

func TestThreadSummaryHiddenWhenDisabled(t *testing.T) {
	pool := testdb.Open(t)
	store, key := testAccount(t, pool)

	svc := threads.New(pool, nil)
	workers := jobs.NewWorkers()
	threads.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	svc.SetJobs(client)

	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, store, nil, nil)
	api.RegisterHandlers(app, srv)

	id := uuid.New()
	created := request(t, app, http.MethodPost, "/api/threads", "Bearer "+key, map[string]any{
		"id":          id.String(),
		"source":      "text",
		"body":        "buy oat milk",
		"captured_at": time.Now().UTC().Format(time.RFC3339),
		"captured_tz": "Europe/London",
	})
	require.Equal(t, http.StatusCreated, created.StatusCode, created.Body)

	_, err = pool.Exec(context.Background(), `UPDATE threads SET summary = $2, summary_stage = 'initial' WHERE id = $1`, id, "Buy oat milk")
	require.NoError(t, err)

	shown := request(t, app, http.MethodGet, "/api/threads/"+id.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, shown.StatusCode, shown.Body)

	var withSummary apitypes.Thread
	require.NoError(t, json.Unmarshal([]byte(shown.Body), &withSummary))
	require.NotNil(t, withSummary.Summary)
	assert.Equal(t, "Buy oat milk", *withSummary.Summary)

	srv.SetThreadSummaries(false)

	hidden := request(t, app, http.MethodGet, "/api/threads/"+id.String(), "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, hidden.StatusCode, hidden.Body)

	var withoutSummary apitypes.Thread
	require.NoError(t, json.Unmarshal([]byte(hidden.Body), &withoutSummary))
	assert.Nil(t, withoutSummary.Summary)
	require.NotEmpty(t, withoutSummary.Messages)
	assert.Equal(t, "buy oat milk", withoutSummary.Messages[0].Body)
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
