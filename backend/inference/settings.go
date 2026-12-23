package inference

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/secrets"
)

const (
	chatSecretName      = "chat_api_key"
	embeddingSecretName = "embedding_api_key"
	legacyOpenAISecret  = "openai_api_key"
)

// Settings are the chat and embedding values the user can change from the app.
type Settings struct {
	ChatBaseURL      string
	ChatModel        string
	Vision           bool
	EmbeddingBaseURL string
	EmbeddingModel   string
}

// PublicSettings is Settings plus whether each endpoint key is stored.
type PublicSettings struct {
	Settings
	ChatKeySet      bool
	EmbeddingKeySet bool
}

// Update is a Settings write. A key is stored only when non-empty.
type Update struct {
	Settings
	ChatAPIKey      string
	EmbeddingAPIKey string
}

// Store persists inference settings and the encrypted endpoint keys.
type Store struct {
	pool    *pgxpool.Pool
	secrets *secrets.Store
}

// DefaultSettings is used when Settings has never been saved.
func DefaultSettings() Settings {
	return Settings{
		ChatBaseURL:      "http://inference:8080/v1",
		ChatModel:        "bonsai-27b",
		Vision:           true,
		EmbeddingBaseURL: "http://inference:8081/v1",
		EmbeddingModel:   "embeddinggemma-300m",
	}
}

// NewStore returns a settings store.
func NewStore(pool *pgxpool.Pool, secretStore *secrets.Store) *Store {
	return &Store{pool: pool, secrets: secretStore}
}

// Defaults returns the built-in values used when no row is stored.
func (s *Store) Defaults() Settings {
	return DefaultSettings()
}

// Load returns stored settings, or the built-in defaults when no row exists.
func (s *Store) Load(ctx context.Context) (Settings, error) {
	var got Settings

	err := s.pool.QueryRow(ctx, `
		SELECT chat_base_url, chat_model, vision, embedding_base_url, embedding_model
		FROM inference_settings WHERE id = true
	`).Scan(&got.ChatBaseURL, &got.ChatModel, &got.Vision, &got.EmbeddingBaseURL, &got.EmbeddingModel)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultSettings(), nil
	}

	if err != nil {
		return Settings{}, fmt.Errorf("load inference settings: %w", err)
	}

	return got, nil
}

// Public returns settings and whether each endpoint key is stored.
func (s *Store) Public(ctx context.Context) (PublicSettings, error) {
	if err := s.migrateLegacyOpenAIKey(ctx); err != nil {
		return PublicSettings{}, err
	}

	settings, err := s.Load(ctx)
	if err != nil {
		return PublicSettings{}, err
	}

	chatSet, err := s.secrets.Has(ctx, chatSecretName)
	if err != nil {
		return PublicSettings{}, err
	}

	embedSet, err := s.secrets.Has(ctx, embeddingSecretName)
	if err != nil {
		return PublicSettings{}, err
	}

	return PublicSettings{Settings: settings, ChatKeySet: chatSet, EmbeddingKeySet: embedSet}, nil
}

// Save writes settings and, when a key is non-empty, the encrypted key.
func (s *Store) Save(ctx context.Context, update Update) error {
	if err := ValidateSettings(update.Settings); err != nil {
		return err
	}

	_, err := s.pool.Exec(ctx, `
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
	`, update.ChatBaseURL, update.ChatModel, update.Vision, update.EmbeddingBaseURL, update.EmbeddingModel)
	if err != nil {
		return fmt.Errorf("save inference settings: %w", err)
	}

	if err := s.putKey(ctx, chatSecretName, update.ChatAPIKey); err != nil {
		return err
	}

	return s.putKey(ctx, embeddingSecretName, update.EmbeddingAPIKey)
}

// ChatKey returns the chat key stored from Settings. An empty string means none is stored.
func (s *Store) ChatKey(ctx context.Context) (string, error) {
	if err := s.migrateLegacyOpenAIKey(ctx); err != nil {
		return "", err
	}

	return s.getKey(ctx, chatSecretName)
}

// EmbeddingKey returns the embedding key stored from Settings. An empty string means none is stored.
func (s *Store) EmbeddingKey(ctx context.Context) (string, error) {
	if err := s.migrateLegacyOpenAIKey(ctx); err != nil {
		return "", err
	}

	return s.getKey(ctx, embeddingSecretName)
}

func (s *Store) putKey(ctx context.Context, name, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}

	return s.secrets.Put(ctx, name, []byte(key))
}

func (s *Store) getKey(ctx context.Context, name string) (string, error) {
	plain, ok, err := s.secrets.Get(ctx, name)
	if err != nil {
		return "", err
	}

	if !ok {
		return "", nil
	}

	return string(plain), nil
}

func (s *Store) migrateLegacyOpenAIKey(ctx context.Context) error {
	legacy, ok, err := s.secrets.Get(ctx, legacyOpenAISecret)
	if errors.Is(err, secrets.ErrNoKey) {
		return nil
	}

	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	settings, err := s.Load(ctx)
	if err != nil {
		return err
	}

	if IsOpenAI(settings.ChatBaseURL) {
		has, err := s.secrets.Has(ctx, chatSecretName)
		if err != nil {
			return err
		}

		if !has {
			if err := s.secrets.Put(ctx, chatSecretName, legacy); err != nil {
				return err
			}
		}
	}

	if IsOpenAI(settings.EmbeddingBaseURL) {
		has, err := s.secrets.Has(ctx, embeddingSecretName)
		if err != nil {
			return err
		}

		if !has {
			if err := s.secrets.Put(ctx, embeddingSecretName, legacy); err != nil {
				return err
			}
		}
	}

	return nil
}

// ValidateSettings checks URLs and required model names.
func ValidateSettings(s Settings) error {
	if err := requireHTTPURL("chat_base_url", s.ChatBaseURL); err != nil {
		return err
	}

	if strings.TrimSpace(s.ChatModel) == "" {
		return fmt.Errorf("chat_model is required")
	}

	if err := requireHTTPURL("embedding_base_url", s.EmbeddingBaseURL); err != nil {
		return err
	}

	if strings.TrimSpace(s.EmbeddingModel) == "" {
		return fmt.Errorf("embedding_model is required")
	}

	return nil
}

func requireHTTPURL(name, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s is required", name)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s is not a valid URL: %w", name, err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s must be an http or https URL", name)
	}

	if u.Host == "" {
		return fmt.Errorf("%s must include a host", name)
	}

	return nil
}

// IsOpenAI reports whether baseURL is the OpenAI API host.
func IsOpenAI(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && strings.EqualFold(u.Hostname(), openAIHost)
}
