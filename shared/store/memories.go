package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const memoryColumns = `
	id, content, tags, source_thread_id,
	last_used_at, use_count, client_time, created_at, updated_at, seq, deleted_at
`

// Memory is one stored fact, including columns the HTTP API does not return.
type Memory struct {
	ID             uuid.UUID
	Content        string
	Tags           []string
	SourceThreadID *uuid.UUID
	LastUsedAt     *time.Time
	UseCount       int
	ClientTime     time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Seq            int64
	DeletedAt      *time.Time
}

// MemoryLink is one typed relation between memories.
type MemoryLink struct {
	ID        uuid.UUID
	FromID    uuid.UUID
	ToID      uuid.UUID
	Relation  string
	CreatedAt time.Time
	UpdatedAt time.Time
	Seq       int64
	DeletedAt *time.Time
}

// MemoryLinkRow is a live link plus the memory at the other end.
type MemoryLinkRow struct {
	ID       uuid.UUID
	FromID   uuid.UUID
	ToID     uuid.UUID
	Relation string
	Linked   Memory
}

// MemoryInsert is the data needed to insert a memory.
type MemoryInsert struct {
	ID             uuid.UUID
	Content        string
	Tags           []string
	SourceThreadID *uuid.UUID
	ClientTime     time.Time
}

// MemoryUpdate is a full write of the mutable memory fields.
type MemoryUpdate struct {
	ID         uuid.UUID
	Content    string
	Tags       []string
	ClientTime time.Time
	Reembed    bool
}

// GetMemory returns a live memory by ID.
func (s *Store) GetMemory(ctx context.Context, id uuid.UUID) (Memory, error) {
	m, err := scanMemory(s.db.QueryRow(ctx, `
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

// MemoryAfter is the keyset position after the last memory of a page.
type MemoryAfter struct {
	UpdatedAt time.Time `json:"updated_at"`
	ID        uuid.UUID `json:"id"`
}

// ListMemories returns live memories, newest first.
// A limit of 0 or less returns every live memory. after continues from that memory.
func (s *Store) ListMemories(ctx context.Context, limit int, after *MemoryAfter) ([]Memory, error) {
	query := `
		SELECT ` + memoryColumns + `
		FROM memories
		WHERE deleted_at IS NULL
	`
	args := []any{}

	if after != nil {
		query += ` AND (updated_at < $1 OR (updated_at = $1 AND id > $2))`

		args = append(args, after.UpdatedAt, after.ID)
	}

	query += ` ORDER BY updated_at DESC, id`

	if limit > 0 {
		query += fmt.Sprintf(` LIMIT $%d`, len(args)+1)

		args = append(args, limit)
	}

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}

	return scanMemories(rows, "list memories")
}

// CountMemories returns how many live memories exist.
func (s *Store) CountMemories(ctx context.Context) (int, error) {
	var n int

	err := s.db.QueryRow(ctx, `
		SELECT count(*)::int
		FROM memories
		WHERE deleted_at IS NULL
	`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count memories: %w", err)
	}

	return n, nil
}

// ListMemoriesLimited returns live memories for an empty search, newest first.
func (s *Store) ListMemoriesLimited(ctx context.Context, limit int) ([]Memory, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE deleted_at IS NULL
		ORDER BY updated_at DESC, id
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list memories for search: %w", err)
	}

	return scanMemories(rows, "list memories for search")
}

// LoadMemoriesByIDs returns live memories in the given id order.
func (s *Store) LoadMemoriesByIDs(ctx context.Context, ids []uuid.UUID) ([]Memory, error) {
	if len(ids) == 0 {
		return []Memory{}, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT `+memoryColumns+`
		FROM memories
		WHERE id = ANY($1) AND deleted_at IS NULL
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("load memories: %w", err)
	}

	found, err := scanMemories(rows, "load memories")
	if err != nil {
		return nil, err
	}

	byID := make(map[uuid.UUID]Memory, len(found))
	for _, m := range found {
		byID[m.ID] = m
	}

	out := make([]Memory, 0, len(ids))
	for _, id := range ids {
		if m, ok := byID[id]; ok {
			out = append(out, m)
		}
	}

	return out, nil
}

// CloseMemoryQuery finds live memories close to a new fact.
type CloseMemoryQuery struct {
	Content   string
	Text      string
	Vector    []float32
	Model     string
	MinCosine float64
	Limit     int
}

// ListCloseMemoryIDs returns live memories that match content, full text, or a close vector.
func (s *Store) ListCloseMemoryIDs(ctx context.Context, q CloseMemoryQuery) ([]uuid.UUID, error) {
	content := strings.TrimSpace(q.Content)
	text := strings.TrimSpace(q.Text)

	if content == "" {
		return []uuid.UUID{}, nil
	}

	if q.Limit <= 0 {
		q.Limit = 15
	}

	if q.MinCosine <= 0 {
		q.MinCosine = 0.85
	}

	if len(q.Vector) == 0 {
		return s.closeMemoryIDsFullText(ctx, content, text, q.Limit)
	}

	rows, err := s.db.Query(ctx, `
		SELECT id
		FROM memories
		WHERE deleted_at IS NULL
		  AND (
		    lower(btrim(content)) = lower(btrim($1))
		    OR ($2 <> '' AND search @@ websearch_to_tsquery('english', $2))
		    OR (
		      embedding IS NOT NULL
		      AND ($4 = '' OR embedding_model = $4)
		      AND (1 - (embedding <=> $3::vector)) >= $5
		    )
		  )
		ORDER BY
		  (lower(btrim(content)) = lower(btrim($1))) DESC,
		  CASE
		    WHEN embedding IS NOT NULL AND ($4 = '' OR embedding_model = $4)
		    THEN embedding <=> $3::vector
		    ELSE 1
		  END,
		  CASE
		    WHEN $2 <> '' THEN ts_rank(search, websearch_to_tsquery('english', $2))
		    ELSE 0
		  END DESC,
		  id
		LIMIT $6
	`, content, text, encodeVector(q.Vector), q.Model, q.MinCosine, q.Limit)
	if err != nil {
		return nil, fmt.Errorf("list close memories: %w", err)
	}

	return collectUUIDs(rows, "list close memories")
}

func (s *Store) closeMemoryIDsFullText(ctx context.Context, content, text string, limit int) ([]uuid.UUID, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id
		FROM memories
		WHERE deleted_at IS NULL
		  AND (
		    lower(btrim(content)) = lower(btrim($1))
		    OR ($2 <> '' AND search @@ websearch_to_tsquery('english', $2))
		  )
		ORDER BY
		  (lower(btrim(content)) = lower(btrim($1))) DESC,
		  CASE
		    WHEN $2 <> '' THEN ts_rank(search, websearch_to_tsquery('english', $2))
		    ELSE 0
		  END DESC,
		  id
		LIMIT $3
	`, content, text, limit)
	if err != nil {
		return nil, fmt.Errorf("list close memories: %w", err)
	}

	return collectUUIDs(rows, "list close memories")
}

// InsertMemory inserts a memory row.
func (s *Store) InsertMemory(ctx context.Context, in MemoryInsert) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO memories (
			id, content, tags, source_thread_id, client_time
		) VALUES ($1, $2, $3, $4, $5)
	`, in.ID, in.Content, in.Tags, in.SourceThreadID, in.ClientTime)
	if err != nil {
		return fmt.Errorf("insert memory: %w", err)
	}

	return nil
}

// UpdateMemory writes the mutable fields. Reembed clears the stored vector.
func (s *Store) UpdateMemory(ctx context.Context, in MemoryUpdate) error {
	var err error
	if in.Reembed {
		_, err = s.db.Exec(ctx, `
			UPDATE memories
			SET content = $2, tags = $3,
			    client_time = $4, updated_at = now(), embedding = NULL, embedding_model = NULL
			WHERE id = $1 AND deleted_at IS NULL
		`, in.ID, in.Content, in.Tags, in.ClientTime)
	} else {
		_, err = s.db.Exec(ctx, `
			UPDATE memories
			SET content = $2, tags = $3,
			    client_time = $4, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL
		`, in.ID, in.Content, in.Tags, in.ClientTime)
	}

	if err != nil {
		return fmt.Errorf("update memory: %w", err)
	}

	return nil
}

// DeleteMemory tombstones a memory.
func (s *Store) DeleteMemory(ctx context.Context, id uuid.UUID, clientTime time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE memories
		SET deleted_at = now(), client_time = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id, clientTime)
	if err != nil {
		return fmt.Errorf("delete memory: %w", err)
	}

	return nil
}

// DeleteMemoryLinks tombstones links that touch a memory.
func (s *Store) DeleteMemoryLinks(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE memory_links
		SET deleted_at = now(), updated_at = now()
		WHERE deleted_at IS NULL AND (from_id = $1 OR to_id = $1)
	`, id)
	if err != nil {
		return fmt.Errorf("delete memory links: %w", err)
	}

	return nil
}

// TouchMemories records that search returned these memories.
func (s *Store) TouchMemories(ctx context.Context, ids []uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
		UPDATE memories
		SET last_used_at = now(), use_count = use_count + 1
		WHERE id = ANY($1) AND deleted_at IS NULL
	`, ids)
	if err != nil {
		return fmt.Errorf("touch memories: %w", err)
	}

	return nil
}

// ListMemoryLinks returns live links that touch the given memories.
func (s *Store) ListMemoryLinks(ctx context.Context, ids []uuid.UUID) ([]MemoryLinkRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT l.id, l.from_id, l.to_id, l.relation, `+qualify(memoryColumns, "m")+`
		FROM memory_links l
		JOIN memories m ON m.id = CASE WHEN l.from_id = ANY($1) THEN l.to_id ELSE l.from_id END
		WHERE l.deleted_at IS NULL
		  AND m.deleted_at IS NULL
		  AND (l.from_id = ANY($1) OR l.to_id = ANY($1))
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list memory links: %w", err)
	}

	return collect(rows, "list memory links", scanMemoryLinkRow)
}

// GetMemoryLink returns a live link for a pair and relation. ok is false when none exists.
func (s *Store) GetMemoryLink(ctx context.Context, from, to uuid.UUID, relation string) (MemoryLink, bool, error) {
	var link MemoryLink

	err := s.db.QueryRow(ctx, `
		SELECT id, from_id, to_id, relation, created_at, updated_at, seq, deleted_at
		FROM memory_links
		WHERE from_id = $1 AND to_id = $2 AND relation = $3 AND deleted_at IS NULL
	`, from, to, relation).Scan(
		&link.ID, &link.FromID, &link.ToID, &link.Relation,
		&link.CreatedAt, &link.UpdatedAt, &link.Seq, &link.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return MemoryLink{}, false, nil
	}

	if err != nil {
		return MemoryLink{}, false, fmt.Errorf("lookup memory link: %w", err)
	}

	return link, true, nil
}

// InsertMemoryLink inserts a typed relation.
func (s *Store) InsertMemoryLink(ctx context.Context, id, from, to uuid.UUID, relation string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO memory_links (id, from_id, to_id, relation)
		VALUES ($1, $2, $3, $4)
	`, id, from, to, relation)
	if err != nil {
		return fmt.Errorf("insert memory link: %w", err)
	}

	return nil
}

// GetMemoryLinkByID returns a link by ID.
func (s *Store) GetMemoryLinkByID(ctx context.Context, id uuid.UUID) (MemoryLink, error) {
	var link MemoryLink

	err := s.db.QueryRow(ctx, `
		SELECT id, from_id, to_id, relation, created_at, updated_at, seq, deleted_at
		FROM memory_links WHERE id = $1
	`, id).Scan(
		&link.ID, &link.FromID, &link.ToID, &link.Relation,
		&link.CreatedAt, &link.UpdatedAt, &link.Seq, &link.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return MemoryLink{}, ErrNotFound
	}

	if err != nil {
		return MemoryLink{}, fmt.Errorf("read memory link: %w", err)
	}

	return link, nil
}

// GetLiveMemoryLinkByID returns a live link by ID.
func (s *Store) GetLiveMemoryLinkByID(ctx context.Context, id uuid.UUID) (MemoryLink, error) {
	link, err := s.GetMemoryLinkByID(ctx, id)
	if err != nil {
		return MemoryLink{}, err
	}

	if link.DeletedAt != nil {
		return MemoryLink{}, ErrNotFound
	}

	return link, nil
}

// DeleteMemoryLink tombstones one live link.
func (s *Store) DeleteMemoryLink(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE memory_links
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return fmt.Errorf("delete memory link: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// InvalidateMemoryEmbeddings drops every stored vector.
func (s *Store) InvalidateMemoryEmbeddings(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		UPDATE memories
		SET embedding = NULL, embedding_model = NULL
		WHERE embedding IS NOT NULL OR embedding_model IS NOT NULL
	`)
	if err != nil {
		return fmt.Errorf("invalidate memory embeddings: %w", err)
	}

	return nil
}

// MemoryEmbedText is the text used to embed one memory.
type MemoryEmbedText struct {
	ID      uuid.UUID
	Content string
	Tags    []string
}

// GetMemoryEmbedText loads the fields needed to embed a live memory. ok is false when missing.
func (s *Store) GetMemoryEmbedText(ctx context.Context, id uuid.UUID) (MemoryEmbedText, bool, error) {
	var row MemoryEmbedText

	err := s.db.QueryRow(ctx, `
		SELECT content, tags
		FROM memories
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&row.Content, &row.Tags)
	if errors.Is(err, pgx.ErrNoRows) {
		return MemoryEmbedText{}, false, nil
	}

	if err != nil {
		return MemoryEmbedText{}, false, fmt.Errorf("load memory for embedding: %w", err)
	}

	row.ID = id

	return row, true, nil
}

// StoreMemoryEmbedding writes a vector for a live memory.
func (s *Store) StoreMemoryEmbedding(ctx context.Context, id uuid.UUID, vector, model string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE memories
		SET embedding = $2::vector, embedding_model = $3
		WHERE id = $1 AND deleted_at IS NULL
	`, id, vector, model)
	if err != nil {
		return fmt.Errorf("store memory embedding: %w", err)
	}

	return nil
}

// ListMemoriesToEmbed returns live memories that lack the current model.
func (s *Store) ListMemoriesToEmbed(ctx context.Context, model string, limit int) ([]MemoryEmbedText, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, content, tags
		FROM memories
		WHERE deleted_at IS NULL
		  AND (embedding IS NULL OR embedding_model IS DISTINCT FROM $1)
		ORDER BY updated_at, id
		LIMIT $2
	`, model, limit)
	if err != nil {
		return nil, fmt.Errorf("list memories to embed: %w", err)
	}

	return collectScan(rows, "list memories to embed", func(row *MemoryEmbedText) []any {
		return []any{&row.ID, &row.Content, &row.Tags}
	}, nil)
}

// CountMemoriesToEmbed counts live memories that lack the current model.
func (s *Store) CountMemoriesToEmbed(ctx context.Context, model string) (int, error) {
	var n int

	err := s.db.QueryRow(ctx, `
		SELECT count(*)
		FROM memories
		WHERE deleted_at IS NULL
		  AND (embedding IS NULL OR embedding_model IS DISTINCT FROM $1)
	`, model).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count memories to embed: %w", err)
	}

	return n, nil
}

func scanMemory(row rowScanner) (Memory, error) {
	var m Memory

	err := row.Scan(
		&m.ID, &m.Content, &m.Tags, &m.SourceThreadID,
		&m.LastUsedAt, &m.UseCount, &m.ClientTime, &m.CreatedAt, &m.UpdatedAt, &m.Seq, &m.DeletedAt,
	)
	if err != nil {
		return Memory{}, err
	}

	if m.Tags == nil {
		m.Tags = []string{}
	}

	return m, nil
}

func scanMemoryLinkRow(row rowScanner) (MemoryLinkRow, error) {
	var rec MemoryLinkRow

	err := row.Scan(
		&rec.ID, &rec.FromID, &rec.ToID, &rec.Relation,
		&rec.Linked.ID, &rec.Linked.Content, &rec.Linked.Tags, &rec.Linked.SourceThreadID,
		&rec.Linked.LastUsedAt, &rec.Linked.UseCount, &rec.Linked.ClientTime, &rec.Linked.CreatedAt, &rec.Linked.UpdatedAt, &rec.Linked.Seq, &rec.Linked.DeletedAt,
	)
	if err != nil {
		return MemoryLinkRow{}, err
	}

	if rec.Linked.Tags == nil {
		rec.Linked.Tags = []string{}
	}

	return rec, nil
}

func scanMemories(rows pgx.Rows, op string) ([]Memory, error) {
	return collect(rows, op, scanMemory)
}

func qualify(columns, alias string) string {
	parts := strings.Split(columns, ",")
	for i, part := range parts {
		parts[i] = alias + "." + strings.TrimSpace(part)
	}

	return strings.Join(parts, ", ")
}
