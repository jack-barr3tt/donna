package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/jobs"
	"github.com/jack-barr3tt/donna/backend/search"
)

const reembedBatch = 32

// EmbedArgs is the River job that embeds one memory.
type EmbedArgs struct {
	MemoryID uuid.UUID `json:"memory_id"`
}

// Kind implements jobs.JobArgs.
func (EmbedArgs) Kind() string { return "memory_embed" }

// ReembedArgs is the River job that re-embeds memories in batches.
type ReembedArgs struct{}

// Kind implements jobs.JobArgs.
func (ReembedArgs) Kind() string { return "memory_reembed" }

// SetJobs attaches the River client used to enqueue embedding jobs.
func (s *Service) SetJobs(jobsClient *jobs.Client) {
	s.jobs = jobsClient
}

// SetEmbedder attaches the live embedding client and model name.
func (s *Service) SetEmbedder(embed func() inference.Embedder, model func() string) {
	s.embedder = embed
	s.embedModel = model
}

// OnEmbeddingSettingsChanged clears stored vectors and enqueues a batch re-embed.
// Search uses full-text until the new vectors are written.
func (s *Service) OnEmbeddingSettingsChanged(ctx context.Context) error {
	if err := s.InvalidateEmbeddings(ctx); err != nil {
		return err
	}

	return s.enqueueReembed(ctx)
}

// InvalidateEmbeddings drops every stored vector so search falls back to full-text.
func (s *Service) InvalidateEmbeddings(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE memories
		SET embedding = NULL, embedding_model = NULL
		WHERE embedding IS NOT NULL OR embedding_model IS NOT NULL
	`)
	if err != nil {
		return fmt.Errorf("invalidate memory embeddings: %w", err)
	}

	return nil
}

// CatchUpEmbeddings enqueues a re-embed when any live memory is missing a
// current vector.
func (s *Service) CatchUpEmbeddings(ctx context.Context) error {
	needed, err := s.needsEmbedding(ctx)
	if err != nil {
		return err
	}

	if !needed {
		return nil
	}

	return s.enqueueReembed(ctx)
}

// EmbedMemory writes the current model's vector for one live memory.
func (s *Service) EmbedMemory(ctx context.Context, id uuid.UUID) error {
	embedder := s.currentEmbedder()
	if embedder == nil {
		return fmt.Errorf("%w: embedding client is not configured", inference.ErrUnavailable)
	}

	if err := embedder.Probe(ctx); err != nil {
		return err
	}

	var (
		subject string
		content string
		tags    []string
	)

	err := s.pool.QueryRow(ctx, `
		SELECT subject, content, tags
		FROM memories
		WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&subject, &content, &tags)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("load memory for embedding: %w", err)
	}

	model := s.currentModel()

	vecs, err := embedder.Embed(ctx, []string{documentText(subject, content, tags)}, inference.KindDocument)
	if err != nil {
		return err
	}

	if len(vecs) != 1 {
		return fmt.Errorf("embed memory: got %d vectors", len(vecs))
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE memories
		SET embedding = $2::vector, embedding_model = $3
		WHERE id = $1 AND deleted_at IS NULL
	`, id, search.EncodeVector(vecs[0]), model)
	if err != nil {
		return fmt.Errorf("store memory embedding: %w", err)
	}

	return nil
}

// Reembed writes vectors for live memories that lack the current model, in batches.
func (s *Service) Reembed(ctx context.Context) error {
	embedder := s.currentEmbedder()
	if embedder == nil {
		return fmt.Errorf("%w: embedding client is not configured", inference.ErrUnavailable)
	}

	if err := embedder.Probe(ctx); err != nil {
		return err
	}

	model := s.currentModel()

	for {
		ids, texts, err := s.pendingEmbeddings(ctx, model, reembedBatch)
		if err != nil {
			return err
		}

		if len(ids) == 0 {
			return nil
		}

		vecs, err := embedder.Embed(ctx, texts, inference.KindDocument)
		if err != nil {
			return err
		}

		if len(vecs) != len(ids) {
			return fmt.Errorf("re-embed memories: got %d vectors, want %d", len(vecs), len(ids))
		}

		for i, id := range ids {
			_, err := s.pool.Exec(ctx, `
				UPDATE memories
				SET embedding = $2::vector, embedding_model = $3
				WHERE id = $1 AND deleted_at IS NULL
			`, id, search.EncodeVector(vecs[i]), model)
			if err != nil {
				return fmt.Errorf("store memory embedding: %w", err)
			}
		}
	}
}

func (s *Service) pendingEmbeddings(ctx context.Context, model string, limit int) ([]uuid.UUID, []string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, subject, content, tags
		FROM memories
		WHERE deleted_at IS NULL
		  AND (embedding IS NULL OR embedding_model IS DISTINCT FROM $1)
		ORDER BY updated_at, id
		LIMIT $2
	`, model, limit)
	if err != nil {
		return nil, nil, fmt.Errorf("list memories to embed: %w", err)
	}
	defer rows.Close()

	var (
		ids   []uuid.UUID
		texts []string
	)

	for rows.Next() {
		var (
			id      uuid.UUID
			subject string
			content string
			tags    []string
		)
		if err := rows.Scan(&id, &subject, &content, &tags); err != nil {
			return nil, nil, fmt.Errorf("scan memory to embed: %w", err)
		}

		ids = append(ids, id)
		texts = append(texts, documentText(subject, content, tags))
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("list memories to embed: %w", err)
	}

	return ids, texts, nil
}

func (s *Service) needsEmbedding(ctx context.Context) (bool, error) {
	model := s.currentModel()

	var n int

	err := s.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM memories
		WHERE deleted_at IS NULL
		  AND (embedding IS NULL OR embedding_model IS DISTINCT FROM $1)
	`, model).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("count memories to embed: %w", err)
	}

	return n > 0, nil
}

func (s *Service) enqueueEmbed(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if s.jobs == nil {
		return nil
	}

	if tx == nil {
		return fmt.Errorf("embed job requires a transaction")
	}

	if err := s.jobs.InsertTx(ctx, tx, EmbedArgs{MemoryID: id}, nil); err != nil {
		return err
	}

	return nil
}

func (s *Service) enqueueReembed(ctx context.Context) error {
	if s.jobs == nil {
		return s.Reembed(ctx)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin re-embed enqueue: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.jobs.InsertTx(ctx, tx, ReembedArgs{}, jobs.UniqueByKind()); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit re-embed enqueue: %w", err)
	}

	return nil
}

func (s *Service) currentEmbedder() inference.Embedder {
	if s.embedder == nil {
		return nil
	}

	return s.embedder()
}

func (s *Service) currentModel() string {
	if s.embedModel == nil {
		return ""
	}

	return s.embedModel()
}

func (s *Service) useHybrid() bool {
	if s.searchMode == "fulltext" {
		return false
	}

	return s.currentEmbedder() != nil
}

func documentText(subject, content string, tags []string) string {
	return strings.TrimSpace(subject + " " + content + " " + strings.Join(tags, " "))
}

func textChanged(in UpdateInput) bool {
	return in.Subject != nil || in.Content != nil || in.Tags != nil
}
