package api_test

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
)

func TestThreadLiveSnapshots(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, key := testAccount(t, pool)

	id := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO threads (id, source, captured_at, captured_tz, trust, status)
		VALUES ($1, 'text', now(), 'Europe/London', 'trusted', 'queued')
	`, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'user', 'book the dentist', now(), nextval('sync_seq'))
	`, uuid.New(), id)
	require.NoError(t, err)

	svc := threads.New(pool, nil)
	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetAuth(store)
	srv.SetLivePool(pool)

	liveCtx, stopLive := context.WithCancel(ctx)
	t.Cleanup(stopLive)
	srv.StartLive(liveCtx)
	api.RegisterHandlers(app, srv)
	srv.RegisterLive(app)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go func() {
		_ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true})
	}()

	t.Cleanup(func() {
		_ = app.Shutdown()
	})

	url := "ws://" + ln.Addr().String() + "/api/threads/" + id.String() + "/live"
	conn := dialLive(t, url)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	require.NoError(t, conn.WriteJSON(map[string]string{"access_token": key}))
	first := readThread(t, conn)
	assert.Equal(t, id.String(), first.Id.String())
	require.NotEmpty(t, first.Messages)
	assert.Equal(t, "book the dentist", first.Messages[0].Body)
	assert.Equal(t, "queued", first.Status)

	_, err = pool.Exec(ctx, `UPDATE threads SET status = 'thinking', updated_at = now() WHERE id = $1`, id)
	require.NoError(t, err)

	second := readThread(t, conn)
	assert.Equal(t, "thinking", second.Status)
}

func TestThreadLiveRejectsBadAuth(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	store, _ := testAccount(t, pool)

	id := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO threads (id, source, captured_at, captured_tz, trust, status)
		VALUES ($1, 'text', now(), 'Europe/London', 'trusted', 'queued')
	`, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'user', 'book the dentist', now(), nextval('sync_seq'))
	`, uuid.New(), id)
	require.NoError(t, err)

	svc := threads.New(pool, nil)
	app := api.NewApp()
	app.Use(auth.Middleware(store, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(svc, store, nil, nil)
	srv.SetAuth(store)
	srv.SetLivePool(pool)
	api.RegisterHandlers(app, srv)
	srv.RegisterLive(app)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go func() {
		_ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true})
	}()

	t.Cleanup(func() {
		_ = app.Shutdown()
	})

	url := "ws://" + ln.Addr().String() + "/api/threads/" + id.String() + "/live"
	conn := dialLive(t, url)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	require.NoError(t, conn.WriteJSON(map[string]string{"access_token": "not-a-token"}))
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = conn.ReadMessage()
	require.Error(t, err)
}

func dialLive(t *testing.T, url string) *websocket.Conn {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)

	var last error

	for time.Now().Before(deadline) {
		conn, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err == nil {
			return conn
		}

		last = err

		time.Sleep(20 * time.Millisecond)
	}

	require.NoError(t, last)

	return nil
}

func readThread(t *testing.T, conn *websocket.Conn) apitypes.Thread {
	t.Helper()

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, msg, err := conn.ReadMessage()
	require.NoError(t, err)

	var thread apitypes.Thread
	require.NoError(t, json.Unmarshal(msg, &thread))

	return thread
}
