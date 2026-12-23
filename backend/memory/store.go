package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Get returns one live memory, with linked memories.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Memory, error) {
	m, err := getMemory(ctx, s.pool, id)
	if err != nil {
		return Memory{}, err
	}

	if err := attachLinks(ctx, s.pool, []*Memory{&m}); err != nil {
		return Memory{}, err
	}

	return m, nil
}

// List returns live memories, newest first, optionally filtered.
func (s *Service) List(ctx context.Context, q Query) ([]Memory, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE deleted_at IS NULL
		  AND ($1::boolean IS NULL OR confirmed = $1)
		ORDER BY updated_at DESC, id
	`, q.Confirmed)
	if err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}

	out, err := scanMemories(rows)
	if err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}

	ptrs := make([]*Memory, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}

	if err := attachLinks(ctx, s.pool, ptrs); err != nil {
		return nil, err
	}

	return out, nil
}

// Search finds memories with the configured searcher, then attaches links.
func (s *Service) Search(ctx context.Context, q Query) ([]Memory, error) {
	if q.Limit <= 0 {
		q.Limit = s.topK
	}

	q.Touch = strings.TrimSpace(q.Text) != ""

	found, err := s.searchMemories(ctx, q)
	if err != nil {
		return nil, err
	}

	if q.Touch && len(found) > 0 {
		ids := make([]uuid.UUID, len(found))
		for i, m := range found {
			ids[i] = m.ID
		}

		if err := s.touch(ctx, ids); err != nil {
			return nil, err
		}
	}

	ptrs := make([]*Memory, len(found))
	for i := range found {
		ptrs[i] = &found[i]
	}

	if err := attachLinks(ctx, s.pool, ptrs); err != nil {
		return nil, err
	}

	return found, nil
}

// Create inserts a memory.
func (s *Service) Create(ctx context.Context, in CreateInput) (Memory, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Memory{}, fmt.Errorf("begin create memory: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	m, err := s.create(ctx, tx, in)
	if err != nil {
		return Memory{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Memory{}, fmt.Errorf("commit create memory: %w", err)
	}

	return m, nil
}

// CreateTx inserts a memory on tx.
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, in CreateInput) (Memory, error) {
	return s.create(ctx, tx, in)
}

func (s *Service) create(ctx context.Context, db querier, in CreateInput) (Memory, error) {
	in.Subject = strings.TrimSpace(in.Subject)
	in.Content = strings.TrimSpace(in.Content)
	in.Tags = cleanTags(in.Tags)

	if in.Subject == "" {
		return Memory{}, wrapInvalid("subject is required")
	}

	if in.Content == "" {
		return Memory{}, wrapInvalid("content is required")
	}

	if in.ClientTime.IsZero() {
		in.ClientTime = time.Now().UTC()
	}

	id := uuid.New()

	_, err := db.Exec(ctx, `
		INSERT INTO memories (
			id, subject, content, tags, pinned, confirmed, source_capture_id, client_time
		) VALUES ($1, $2, $3, $4, false, $5, $6, $7)
	`, id, in.Subject, in.Content, in.Tags, in.Confirmed, in.SourceCaptureID, in.ClientTime)
	if err != nil {
		return Memory{}, fmt.Errorf("insert memory: %w", err)
	}

	if err := s.enqueueEmbed(ctx, asTx(db), id); err != nil {
		return Memory{}, err
	}

	return getMemory(ctx, db, id)
}

// Update changes a memory. An older client_time is ignored.
func (s *Service) Update(ctx context.Context, in UpdateInput) (Memory, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Memory{}, fmt.Errorf("begin update memory: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	m, err := s.update(ctx, tx, in)
	if err != nil {
		return Memory{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Memory{}, fmt.Errorf("commit update memory: %w", err)
	}

	return m, nil
}

// UpdateTx changes a memory on tx.
func (s *Service) UpdateTx(ctx context.Context, tx pgx.Tx, in UpdateInput) (Memory, error) {
	return s.update(ctx, tx, in)
}

func (s *Service) update(ctx context.Context, db querier, in UpdateInput) (Memory, error) {
	if in.ID == uuid.Nil {
		return Memory{}, wrapInvalid("id is required")
	}

	if in.Subject == nil && in.Content == nil && in.Tags == nil && in.Confirmed == nil && in.Pinned == nil {
		return Memory{}, wrapInvalid("no fields to update")
	}

	current, err := getMemory(ctx, db, in.ID)
	if err != nil {
		return Memory{}, err
	}

	if in.ClientTime.IsZero() {
		in.ClientTime = time.Now().UTC()
	}

	if in.ClientTime.Before(current.ClientTime) {
		if err := attachLinks(ctx, db, []*Memory{&current}); err != nil {
			return Memory{}, err
		}

		return current, nil
	}

	subject := current.Subject
	if in.Subject != nil {
		subject = strings.TrimSpace(*in.Subject)
		if subject == "" {
			return Memory{}, wrapInvalid("subject is required")
		}
	}

	content := current.Content
	if in.Content != nil {
		content = strings.TrimSpace(*in.Content)
		if content == "" {
			return Memory{}, wrapInvalid("content is required")
		}
	}

	tags := current.Tags
	if in.Tags != nil {
		tags = cleanTags(*in.Tags)
	}

	confirmed := current.Confirmed
	if in.Confirmed != nil {
		confirmed = *in.Confirmed
	}

	pinned := current.Pinned
	if in.Pinned != nil {
		pinned = *in.Pinned
	}

	reembed := textChanged(in) && (subject != current.Subject || content != current.Content || !sameTags(tags, current.Tags))

	if reembed {
		_, err = db.Exec(ctx, `
			UPDATE memories
			SET subject = $2, content = $3, tags = $4, confirmed = $5, pinned = $6,
			    client_time = $7, updated_at = now(), embedding = NULL, embedding_model = NULL
			WHERE id = $1 AND deleted_at IS NULL
		`, in.ID, subject, content, tags, confirmed, pinned, in.ClientTime)
	} else {
		_, err = db.Exec(ctx, `
			UPDATE memories
			SET subject = $2, content = $3, tags = $4, confirmed = $5, pinned = $6,
			    client_time = $7, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL
		`, in.ID, subject, content, tags, confirmed, pinned, in.ClientTime)
	}

	if err != nil {
		return Memory{}, fmt.Errorf("update memory: %w", err)
	}

	if reembed {
		if err := s.enqueueEmbed(ctx, asTx(db), in.ID); err != nil {
			return Memory{}, err
		}
	}

	m, err := getMemory(ctx, db, in.ID)
	if err != nil {
		return Memory{}, err
	}

	if err := attachLinks(ctx, db, []*Memory{&m}); err != nil {
		return Memory{}, err
	}

	return m, nil
}

// Pin sets pinned. An older client_time is ignored.
func (s *Service) Pin(ctx context.Context, id uuid.UUID, pinned bool, clientTime time.Time) (Memory, error) {
	return s.Update(ctx, UpdateInput{ID: id, Pinned: &pinned, ClientTime: clientTime})
}

// PinTx sets pinned on tx.
func (s *Service) PinTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, pinned bool, clientTime time.Time) (Memory, error) {
	return s.update(ctx, tx, UpdateInput{ID: id, Pinned: &pinned, ClientTime: clientTime})
}

// Delete tombstones a memory and its links. An older client_time is ignored.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, clientTime time.Time) error {
	return s.delete(ctx, s.pool, id, clientTime)
}

// DeleteTx tombstones a memory on tx.
func (s *Service) DeleteTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, clientTime time.Time) error {
	return s.delete(ctx, tx, id, clientTime)
}

func (s *Service) delete(ctx context.Context, db querier, id uuid.UUID, clientTime time.Time) error {
	current, err := getMemory(ctx, db, id)
	if err != nil {
		return err
	}

	if clientTime.IsZero() {
		clientTime = time.Now().UTC()
	}

	if clientTime.Before(current.ClientTime) {
		return nil
	}

	_, err = db.Exec(ctx, `
		UPDATE memories
		SET deleted_at = now(), client_time = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, clientTime)
	if err != nil {
		return fmt.Errorf("delete memory: %w", err)
	}

	_, err = db.Exec(ctx, `
		UPDATE memory_links
		SET deleted_at = now(), updated_at = now()
		WHERE deleted_at IS NULL AND (from_id = $1 OR to_id = $1)
	`, id)
	if err != nil {
		return fmt.Errorf("delete memory links: %w", err)
	}

	return nil
}

// Link records a typed relation. Linking the same pair and relation again is a no-op.
func (s *Service) Link(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
	return s.link(ctx, s.pool, from, to, relation)
}

// LinkTx records a typed relation on tx.
func (s *Service) LinkTx(ctx context.Context, tx pgx.Tx, from, to uuid.UUID, relation string) (Link, error) {
	return s.link(ctx, tx, from, to, relation)
}

func (s *Service) link(ctx context.Context, db querier, from, to uuid.UUID, relation string) (Link, error) {
	relation = strings.TrimSpace(relation)

	if from == uuid.Nil || to == uuid.Nil {
		return Link{}, wrapInvalid("from and to are required")
	}

	if from == to {
		return Link{}, wrapInvalid("cannot link a memory to itself")
	}

	if relation == "" {
		return Link{}, wrapInvalid("relation is required")
	}

	if _, err := getMemory(ctx, db, from); err != nil {
		return Link{}, err
	}

	if _, err := getMemory(ctx, db, to); err != nil {
		return Link{}, err
	}

	var existing Link

	err := db.QueryRow(ctx, `
		SELECT id, from_id, to_id, relation, created_at, updated_at, seq, deleted_at
		FROM memory_links
		WHERE from_id = $1 AND to_id = $2 AND relation = $3 AND deleted_at IS NULL
	`, from, to, relation).Scan(
		&existing.ID, &existing.FromID, &existing.ToID, &existing.Relation,
		&existing.CreatedAt, &existing.UpdatedAt, &existing.Seq, &existing.DeletedAt,
	)
	if err == nil {
		return existing, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return Link{}, fmt.Errorf("lookup memory link: %w", err)
	}

	id := uuid.New()

	_, err = db.Exec(ctx, `
		INSERT INTO memory_links (id, from_id, to_id, relation)
		VALUES ($1, $2, $3, $4)
	`, id, from, to, relation)
	if err != nil {
		return Link{}, fmt.Errorf("insert memory link: %w", err)
	}

	var link Link

	err = db.QueryRow(ctx, `
		SELECT id, from_id, to_id, relation, created_at, updated_at, seq, deleted_at
		FROM memory_links WHERE id = $1
	`, id).Scan(
		&link.ID, &link.FromID, &link.ToID, &link.Relation,
		&link.CreatedAt, &link.UpdatedAt, &link.Seq, &link.DeletedAt,
	)
	if err != nil {
		return Link{}, fmt.Errorf("read memory link: %w", err)
	}

	return link, nil
}

func (s *Service) touch(ctx context.Context, ids []uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE memories
		SET last_used_at = now(), use_count = use_count + 1, updated_at = now()
		WHERE id = ANY($1) AND deleted_at IS NULL
	`, ids)
	if err != nil {
		return fmt.Errorf("touch memories: %w", err)
	}

	return nil
}

func getMemory(ctx context.Context, db querier, id uuid.UUID) (Memory, error) {
	m, err := scanMemory(db.QueryRow(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE id = $1 AND deleted_at IS NULL
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Memory{}, ErrNotFound
	}

	if err != nil {
		return Memory{}, fmt.Errorf("get memory: %w", err)
	}

	return m, nil
}

func attachLinks(ctx context.Context, db querier, memories []*Memory) error {
	if len(memories) == 0 {
		return nil
	}

	ids := make([]uuid.UUID, len(memories))
	byID := make(map[uuid.UUID]*Memory, len(memories))

	for i, m := range memories {
		ids[i] = m.ID
		byID[m.ID] = m
		m.Linked = []Linked{}
	}

	rows, err := db.Query(ctx, `
		SELECT l.from_id, l.to_id, l.relation, `+qualify(memoryColumns, "m")+`
		FROM memory_links l
		JOIN memories m ON m.id = CASE WHEN l.from_id = ANY($1) THEN l.to_id ELSE l.from_id END
		WHERE l.deleted_at IS NULL
		  AND m.deleted_at IS NULL
		  AND (l.from_id = ANY($1) OR l.to_id = ANY($1))
	`, ids)
	if err != nil {
		return fmt.Errorf("list memory links: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			from, to uuid.UUID
			relation string
			linked   Memory
		)
		if err := rows.Scan(
			&from, &to, &relation,
			&linked.ID, &linked.Subject, &linked.Content, &linked.Tags, &linked.Pinned, &linked.Confirmed, &linked.SourceCaptureID,
			&linked.LastUsedAt, &linked.UseCount, &linked.ClientTime, &linked.CreatedAt, &linked.UpdatedAt, &linked.Seq, &linked.DeletedAt,
		); err != nil {
			return fmt.Errorf("scan memory link: %w", err)
		}

		if linked.Tags == nil {
			linked.Tags = []string{}
		}

		item := Linked{Memory: linked, Relation: relation, FromID: from, ToID: to}
		if owner, ok := byID[from]; ok && from != linked.ID {
			owner.Linked = append(owner.Linked, item)
		}

		if owner, ok := byID[to]; ok && to != linked.ID {
			owner.Linked = append(owner.Linked, item)
		}
	}

	return rows.Err()
}

func qualify(columns, alias string) string {
	parts := strings.Split(columns, ",")
	for i, part := range parts {
		parts[i] = alias + "." + strings.TrimSpace(part)
	}

	return strings.Join(parts, ", ")
}

func asTx(db querier) pgx.Tx {
	tx, _ := db.(pgx.Tx)
	return tx
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}
