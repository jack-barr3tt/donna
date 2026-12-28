package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/threads"
)

const (
	threadNotifyChannel = "donna_thread"
	liveAuthTimeout     = 10 * time.Second
	liveListenRetry     = time.Second
)

type liveAuthMessage struct {
	AccessToken string `json:"access_token"`
}

type liveHub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan struct{}]struct{}
}

func newLiveHub() *liveHub {
	return &liveHub{subs: make(map[uuid.UUID]map[chan struct{}]struct{})}
}

func (h *liveHub) subscribe(id uuid.UUID) chan struct{} {
	ch := make(chan struct{}, 1)

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.subs[id] == nil {
		h.subs[id] = make(map[chan struct{}]struct{})
	}

	h.subs[id][ch] = struct{}{}

	return ch
}

func (h *liveHub) unsubscribe(id uuid.UUID, ch chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()

	subs := h.subs[id]
	if subs == nil {
		return
	}

	delete(subs, ch)

	if len(subs) == 0 {
		delete(h.subs, id)
	}
}

func (h *liveHub) notify(id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for ch := range h.subs[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (h *liveHub) notifyAll() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, subs := range h.subs {
		for ch := range subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

// SetLivePool sets the pool used to LISTEN for thread-thread changes.
func (s *Server) SetLivePool(pool *pgxpool.Pool) {
	s.livePool = pool
	if s.hub == nil {
		s.hub = newLiveHub()
	}
}

// StartLive LISTENs for thread-thread writes until ctx is cancelled.
func (s *Server) StartLive(ctx context.Context) {
	if s.livePool == nil {
		return
	}

	if s.hub == nil {
		s.hub = newLiveHub()
	}

	go s.listenLive(ctx)
}

// RegisterLive adds GET /api/threads/{id}/live.
func (s *Server) RegisterLive(app *fiber.App) {
	app.Use("/api/threads/:id/live", func(c fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}

		return fiber.ErrUpgradeRequired
	})
	app.Get("/api/threads/:id/live", websocket.New(s.serveLive, websocket.Config{
		AllowEmptyOrigin: true,
	}))
}

func (s *Server) listenLive(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}

		if err := s.listenLiveOnce(ctx); err != nil && ctx.Err() == nil {
			slog.Error("thread live listen", "err", err)
		}

		timer := time.NewTimer(liveListenRetry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Server) listenLiveOnce(ctx context.Context) error {
	conn, err := s.livePool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN "+threadNotifyChannel); err != nil {
		return err
	}

	s.hub.notifyAll()

	for {
		notification, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}

		id, err := uuid.Parse(notification.Payload)
		if err != nil {
			continue
		}

		s.hub.notify(id)
	}
}

func (s *Server) serveLive(c *websocket.Conn) {
	defer func() {
		_ = c.Close()
	}()

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return
	}

	if err := s.authLive(c); err != nil {
		return
	}

	if s.hub == nil {
		s.hub = newLiveHub()
	}

	updates := s.hub.subscribe(id)
	defer s.hub.unsubscribe(id, updates)

	if err := s.writeLiveSnapshot(c, id); err != nil {
		return
	}

	closed := make(chan struct{})

	go func() {
		defer close(closed)

		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-closed:
			return
		case <-updates:
			if err := s.writeLiveSnapshot(c, id); err != nil {
				return
			}
		}
	}
}

func (s *Server) authLive(c *websocket.Conn) error {
	if err := c.SetReadDeadline(time.Now().Add(liveAuthTimeout)); err != nil {
		return err
	}

	_, msg, err := c.ReadMessage()
	if err != nil {
		return err
	}

	if err := c.SetReadDeadline(time.Time{}); err != nil {
		return err
	}

	var body liveAuthMessage
	if err := json.Unmarshal(msg, &body); err != nil {
		return err
	}

	if s.account == nil || body.AccessToken == "" {
		return errors.New("unauthorized")
	}

	_, err = s.account.Authenticate(context.Background(), body.AccessToken)

	return err
}

func (s *Server) writeLiveSnapshot(c *websocket.Conn, id uuid.UUID) error {
	detail, err := s.threadSnapshot(context.Background(), id)
	if err != nil {
		return err
	}

	return c.WriteJSON(detail)
}

func (s *Server) threadSnapshot(ctx context.Context, id uuid.UUID) (apitypes.Thread, error) {
	if s.threads == nil {
		return apitypes.Thread{}, threads.ErrNotFound
	}

	cap, err := s.threads.Get(ctx, id)
	if err != nil {
		return apitypes.Thread{}, err
	}

	return s.threadDetail(ctx, cap)
}
