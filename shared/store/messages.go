package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// MessageRoleUser is a user turn.
	MessageRoleUser = "user"
	// MessageRoleAgent is an agent round.
	MessageRoleAgent = "agent"
)

// Message is one user or agent turn on a thread.
type Message struct {
	ID        uuid.UUID
	ThreadID  uuid.UUID
	Role      string
	Body      string
	CreatedAt time.Time
	Seq       int64
	DeletedAt *time.Time
}

// InsertMessage stores a user or agent turn.
func (s *Store) InsertMessage(ctx context.Context, msg Message) error {
	if msg.ID == uuid.Nil {
		msg.ID = uuid.New()
	}

	if msg.Role == "" {
		msg.Role = MessageRoleUser
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at)
		VALUES ($1, $2, $3, $4, COALESCE($5, now()))
	`, msg.ID, msg.ThreadID, msg.Role, msg.Body, nullableTime(msg.CreatedAt))
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}

	return nil
}

// UpdateFirstMessageBody sets the opening user turn to body.
func (s *Store) UpdateFirstMessageBody(ctx context.Context, threadID uuid.UUID, body string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE messages
		SET body = $2
		WHERE id = (
			SELECT id FROM messages
			WHERE thread_id = $1 AND role = 'user' AND deleted_at IS NULL
			ORDER BY created_at ASC, seq ASC
			LIMIT 1
		)
	`, threadID, body)
	if err != nil {
		return fmt.Errorf("update first message: %w", err)
	}

	return nil
}

// FirstUserMessageBody returns the opening user turn, or empty if none.
func (s *Store) FirstUserMessageBody(ctx context.Context, threadID uuid.UUID) (string, error) {
	var body string

	err := s.db.QueryRow(ctx, `
		SELECT body FROM messages
		WHERE thread_id = $1 AND role = 'user' AND deleted_at IS NULL
		ORDER BY created_at ASC, seq ASC
		LIMIT 1
	`, threadID).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("first user message: %w", err)
	}

	return body, nil
}

// LatestUserMessageBodyBefore returns the latest user turn at or before at,
// falling back to the opening user turn.
func (s *Store) LatestUserMessageBodyBefore(ctx context.Context, threadID uuid.UUID, at time.Time) (string, error) {
	var body string

	err := s.db.QueryRow(ctx, `
		SELECT body FROM messages
		WHERE thread_id = $1 AND role = 'user' AND deleted_at IS NULL
		  AND created_at <= $2
		ORDER BY created_at DESC, seq DESC
		LIMIT 1
	`, threadID, at).Scan(&body)
	if err == nil {
		return body, nil
	}

	return s.FirstUserMessageBody(ctx, threadID)
}

// ListMessagesByThreadIDs returns live turns for the given threads.
func (s *Store) ListMessagesByThreadIDs(ctx context.Context, ids []uuid.UUID) ([]Message, error) {
	if len(ids) == 0 {
		return []Message{}, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT id, thread_id, role, body, created_at, seq, deleted_at
		FROM messages
		WHERE deleted_at IS NULL AND thread_id = ANY($1)
		ORDER BY thread_id, created_at, seq
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	return collectScan(rows, "list messages", func(msg *Message) []any {
		return []any{&msg.ID, &msg.ThreadID, &msg.Role, &msg.Body, &msg.CreatedAt, &msg.Seq, &msg.DeletedAt}
	}, nil)
}

// CountThreadMessages counts live user turns on a thread.
func (s *Store) CountThreadMessages(ctx context.Context, threadID uuid.UUID) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM messages
		WHERE thread_id = $1 AND role = 'user' AND deleted_at IS NULL
	`, threadID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count messages: %w", err)
	}

	return n, nil
}

// PullMessages returns message rows with seq > since.
func (s *Store) PullMessages(ctx context.Context, since int64, limit int) ([]Message, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, thread_id, role, body, created_at, seq, deleted_at
		FROM messages
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull messages: %w", err)
	}

	return collectScan(rows, "pull messages", func(msg *Message) []any {
		return []any{&msg.ID, &msg.ThreadID, &msg.Role, &msg.Body, &msg.CreatedAt, &msg.Seq, &msg.DeletedAt}
	}, nil)
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}

	return value
}
