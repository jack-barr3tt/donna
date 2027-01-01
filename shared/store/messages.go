package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// MessageRoleUser is a user turn.
	MessageRoleUser = "user"
	// MessageRoleAgent is an agent turn.
	MessageRoleAgent = "agent"
)

// Message is one user or agent turn on a thread.
type Message struct {
	ID               uuid.UUID
	ThreadID         uuid.UUID
	Role             string
	Body             string
	Trigger          string
	Model            string
	PromptName       string
	PromptVersion    string
	Tainted          bool
	RawOutput        string
	Outcome          string
	ValidationErrors json.RawMessage
	LatencyMS        int
	CreatedAt        time.Time
	Seq              int64
	DeletedAt        *time.Time
}

const messageSelect = `
	SELECT id, thread_id, role, body,
	       COALESCE(trigger, ''), COALESCE(model, ''), COALESCE(prompt_name, ''),
	       COALESCE(prompt_version, ''), tainted, COALESCE(raw_output, ''),
	       COALESCE(outcome, ''), validation_errors, COALESCE(latency_ms, 0),
	       created_at, seq, deleted_at
	FROM messages
`

// InsertMessage stores a user or agent turn.
func (s *Store) InsertMessage(ctx context.Context, msg Message) error {
	if msg.ID == uuid.Nil {
		msg.ID = uuid.New()
	}

	if msg.Role == "" {
		msg.Role = MessageRoleUser
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO messages (
			id, thread_id, role, body, trigger, model, prompt_name, prompt_version,
			tainted, raw_output, outcome, validation_errors, latency_ms, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, COALESCE($14, now()))
	`, msg.ID, msg.ThreadID, msg.Role, msg.Body, nullIfEmpty(msg.Trigger), nullIfEmpty(msg.Model),
		nullIfEmpty(msg.PromptName), nullIfEmpty(msg.PromptVersion), msg.Tainted,
		nullIfEmpty(msg.RawOutput), nullIfEmpty(msg.Outcome), nullableJSON(msg.ValidationErrors),
		nullIfZero(msg.LatencyMS), nullableTime(msg.CreatedAt))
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

// FirstUserMessageID returns the opening user message ID.
func (s *Store) FirstUserMessageID(ctx context.Context, threadID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID

	err := s.db.QueryRow(ctx, `
		SELECT id FROM messages
		WHERE thread_id = $1 AND role = 'user' AND deleted_at IS NULL
		ORDER BY created_at ASC, seq ASC
		LIMIT 1
	`, threadID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("first user message id: %w", err)
	}

	return id, nil
}

// ListOpeningBodies returns the opening user turn for each thread.
func (s *Store) ListOpeningBodies(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT ON (thread_id) thread_id, body
		FROM messages
		WHERE thread_id = ANY($1) AND role = 'user' AND deleted_at IS NULL
		ORDER BY thread_id, created_at ASC, seq ASC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list opening bodies: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id   uuid.UUID
			body string
		)
		if err := rows.Scan(&id, &body); err != nil {
			return nil, fmt.Errorf("list opening bodies: %w", err)
		}

		out[id] = body
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list opening bodies: %w", err)
	}

	return out, nil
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

// ListMessagesByThreadIDs returns live turns for the given threads.
func (s *Store) ListMessagesByThreadIDs(ctx context.Context, ids []uuid.UUID) ([]Message, error) {
	if len(ids) == 0 {
		return []Message{}, nil
	}

	rows, err := s.db.Query(ctx, messageSelect+`
		WHERE deleted_at IS NULL AND thread_id = ANY($1)
		ORDER BY thread_id, created_at, seq
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	return collect(rows, "list messages", scanMessage)
}

// ListAgentMessages returns live agent turns for a thread, oldest first.
func (s *Store) ListAgentMessages(ctx context.Context, threadID uuid.UUID) ([]Message, error) {
	rows, err := s.db.Query(ctx, messageSelect+`
		WHERE thread_id = $1 AND role = 'agent' AND deleted_at IS NULL
		ORDER BY created_at ASC, seq ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list agent messages: %w", err)
	}

	return collect(rows, "list agent messages", scanMessage)
}

// CountAgentMessages returns how many live agent turns a thread has.
func (s *Store) CountAgentMessages(ctx context.Context, threadID uuid.UUID) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM messages
		WHERE thread_id = $1 AND role = 'agent' AND deleted_at IS NULL
	`, threadID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count agent messages: %w", err)
	}

	return n, nil
}

// MarkMessageTainted records that an agent message saw untrusted tool output.
func (s *Store) MarkMessageTainted(ctx context.Context, messageID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE messages SET tainted = true WHERE id = $1
	`, messageID)
	if err != nil {
		return fmt.Errorf("mark message tainted: %w", err)
	}

	return nil
}

// PullMessages returns message rows with seq > since.
func (s *Store) PullMessages(ctx context.Context, since int64, limit int) ([]Message, error) {
	rows, err := s.db.Query(ctx, messageSelect+`
		WHERE `+VisibleSeqSQL+`
		ORDER BY seq
		LIMIT $2
	`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("pull messages: %w", err)
	}

	return collect(rows, "pull messages", scanMessage)
}

func scanMessage(row rowScanner) (Message, error) {
	var msg Message

	err := row.Scan(
		&msg.ID, &msg.ThreadID, &msg.Role, &msg.Body,
		&msg.Trigger, &msg.Model, &msg.PromptName, &msg.PromptVersion,
		&msg.Tainted, &msg.RawOutput, &msg.Outcome, &msg.ValidationErrors, &msg.LatencyMS,
		&msg.CreatedAt, &msg.Seq, &msg.DeletedAt,
	)

	return msg, err
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}

	return value
}

func nullIfZero(n int) any {
	if n == 0 {
		return nil
	}

	return n
}
