package inference

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/config"
	"github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	chatSecretName      = "chat_api_key"
	embeddingSecretName = "embedding_api_key"
	summarySecretName   = "summary_api_key"
	legacyOpenAISecret  = "openai_api_key"
)

// Settings are the chat, summary and embedding values the user can change from the app.
type Settings struct {
	ChatBaseURL      string
	ChatModel        string
	Vision           bool
	EmbeddingBaseURL string
	EmbeddingModel   string
	SummaryBaseURL   string
	SummaryModel     string
}

// PublicSettings is Settings plus whether each endpoint key is stored.
type PublicSettings struct {
	Settings
	ChatKeySet      bool
	EmbeddingKeySet bool
	SummaryKeySet   bool
}

// Update is a Settings write. A key is stored only when non-empty.
type Update struct {
	Settings
	ChatAPIKey      string
	EmbeddingAPIKey string
	SummaryAPIKey   string
}

// Store persists inference settings and the encrypted endpoint keys.
type Store struct {
	db      *store.Store
	secrets *secrets.Store
}

// DefaultSettings is used when Settings has never been saved.
func DefaultSettings() Settings {
	return Settings{}
}

// NewStore returns a settings store.
func NewStore(pool *pgxpool.Pool, secretStore *secrets.Store) *Store {
	return &Store{db: store.New(pool), secrets: secretStore}
}

// Defaults returns the built-in values used when no row is stored.
func (s *Store) Defaults() Settings {
	return DefaultSettings()
}

// Load returns stored settings, or the built-in defaults when no row exists.
func (s *Store) Load(ctx context.Context) (Settings, error) {
	got, ok, err := s.db.LoadInferenceSettings(ctx)
	if err != nil {
		return Settings{}, err
	}

	if !ok {
		return DefaultSettings(), nil
	}

	return Settings{
		ChatBaseURL:      got.ChatBaseURL,
		ChatModel:        got.ChatModel,
		Vision:           got.Vision,
		EmbeddingBaseURL: got.EmbeddingBaseURL,
		EmbeddingModel:   got.EmbeddingModel,
		SummaryBaseURL:   got.SummaryBaseURL,
		SummaryModel:     got.SummaryModel,
	}, nil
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

	summarySet, err := s.secrets.Has(ctx, summarySecretName)
	if err != nil {
		return PublicSettings{}, err
	}

	return PublicSettings{Settings: settings, ChatKeySet: chatSet, EmbeddingKeySet: embedSet, SummaryKeySet: summarySet}, nil
}

// Save writes settings and, when a key is non-empty, the encrypted key.
func (s *Store) Save(ctx context.Context, update Update) error {
	if err := ValidateSettings(update.Settings); err != nil {
		return err
	}

	if err := s.db.SaveInferenceSettings(ctx, store.InferenceSettings{
		ChatBaseURL:      update.ChatBaseURL,
		ChatModel:        update.ChatModel,
		Vision:           update.Vision,
		EmbeddingBaseURL: update.EmbeddingBaseURL,
		EmbeddingModel:   update.EmbeddingModel,
		SummaryBaseURL:   update.SummaryBaseURL,
		SummaryModel:     update.SummaryModel,
	}); err != nil {
		return err
	}

	if err := s.putKey(ctx, chatSecretName, update.ChatAPIKey); err != nil {
		return err
	}

	if err := s.putKey(ctx, embeddingSecretName, update.EmbeddingAPIKey); err != nil {
		return err
	}

	return s.putKey(ctx, summarySecretName, update.SummaryAPIKey)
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

// SummaryKey returns the summary key stored from Settings. An empty string means none is stored.
func (s *Store) SummaryKey(ctx context.Context) (string, error) {
	if err := s.migrateLegacyOpenAIKey(ctx); err != nil {
		return "", err
	}

	return s.getKey(ctx, summarySecretName)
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

	if IsOpenAI(settings.SummaryBaseURL) {
		has, err := s.secrets.Has(ctx, summarySecretName)
		if err != nil {
			return err
		}

		if !has {
			if err := s.secrets.Put(ctx, summarySecretName, legacy); err != nil {
				return err
			}
		}
	}

	return nil
}

// ValidateSettings checks URLs and required model names.
func ValidateSettings(s Settings) error {
	if err := config.RequireHTTPURL("chat_base_url", s.ChatBaseURL); err != nil {
		return err
	}

	if strings.TrimSpace(s.ChatModel) == "" {
		return fmt.Errorf("chat_model is required")
	}

	if err := config.RequireHTTPURL("embedding_base_url", s.EmbeddingBaseURL); err != nil {
		return err
	}

	if strings.TrimSpace(s.EmbeddingModel) == "" {
		return fmt.Errorf("embedding_model is required")
	}

	if err := config.RequireHTTPURL("summary_base_url", s.SummaryBaseURL); err != nil {
		return err
	}

	if strings.TrimSpace(s.SummaryModel) == "" {
		return fmt.Errorf("summary_model is required")
	}

	return nil
}

// IsOpenAI reports whether baseURL is the OpenAI API host.
func IsOpenAI(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && strings.EqualFold(u.Hostname(), openAIHost)
}
