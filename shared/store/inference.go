package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// InferenceSettings is the stored chat and embedding configuration.
type InferenceSettings struct {
	ChatBaseURL      string
	ChatModel        string
	Vision           bool
	EmbeddingBaseURL string
	EmbeddingModel   string
}

// LoadInferenceSettings returns stored settings. ok is false when no row exists.
func (s *Store) LoadInferenceSettings(ctx context.Context) (InferenceSettings, bool, error) {
	var got InferenceSettings

	err := s.db.QueryRow(ctx, `
		SELECT chat_base_url, chat_model, vision, embedding_base_url, embedding_model
		FROM inference_settings WHERE id = true
	`).Scan(&got.ChatBaseURL, &got.ChatModel, &got.Vision, &got.EmbeddingBaseURL, &got.EmbeddingModel)
	if errors.Is(err, pgx.ErrNoRows) {
		return InferenceSettings{}, false, nil
	}

	if err != nil {
		return InferenceSettings{}, false, fmt.Errorf("load inference settings: %w", err)
	}

	return got, true, nil
}

// SaveInferenceSettings writes settings.
func (s *Store) SaveInferenceSettings(ctx context.Context, got InferenceSettings) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO inference_settings (
			id, chat_base_url, chat_model, vision, embedding_base_url, embedding_model, updated_at
		) VALUES (true, $1, $2, $3, $4, $5, now())
		ON CONFLICT (id) DO UPDATE SET
			chat_base_url = EXCLUDED.chat_base_url,
			chat_model = EXCLUDED.chat_model,
			vision = EXCLUDED.vision,
			embedding_base_url = EXCLUDED.embedding_base_url,
			embedding_model = EXCLUDED.embedding_model,
			updated_at = now()
	`, got.ChatBaseURL, got.ChatModel, got.Vision, got.EmbeddingBaseURL, got.EmbeddingModel)
	if err != nil {
		return fmt.Errorf("save inference settings: %w", err)
	}

	return nil
}
