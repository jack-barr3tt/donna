package inference

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Runtime holds the live chat, summary and embedding clients. Settings changes
// rebuild those clients so the next probe, agent, summary or embedding job uses them.
type Runtime struct {
	mu sync.RWMutex

	store      *Store
	timeout    time.Duration
	dimensions int

	settings Settings
	chat     Chat
	summary  Chat
	embed    Embedder
	recorder Recorder

	onEmbeddingChange func(context.Context) error
}

// RuntimeConfig is the static inference config.
type RuntimeConfig struct {
	Timeout    time.Duration
	Dimensions int
}

// NewRuntime loads settings and builds the current clients.
func NewRuntime(ctx context.Context, store *Store, cfg RuntimeConfig) (*Runtime, error) {
	r := &Runtime{
		store:      store,
		timeout:    cfg.Timeout,
		dimensions: cfg.Dimensions,
	}
	if err := r.reload(ctx); err != nil {
		return nil, err
	}

	return r, nil
}

// Settings returns the public settings view.
func (r *Runtime) Settings(ctx context.Context) (PublicSettings, error) {
	return r.store.Public(ctx)
}

// Update saves settings, coerces vision when the model cannot accept images,
// and rebuilds the live clients.
func (r *Runtime) Update(ctx context.Context, update Update) (PublicSettings, error) {
	if err := ValidateSettings(update.Settings); err != nil {
		return PublicSettings{}, err
	}

	chatKey, err := r.store.ChatKey(ctx)
	if err != nil {
		return PublicSettings{}, err
	}

	if update.ChatAPIKey != "" {
		chatKey = update.ChatAPIKey
	}

	if update.Vision {
		chat, err := NewChat(ChatConfig{
			BaseURL: update.ChatBaseURL,
			Model:   update.ChatModel,
			Vision:  true,
			Timeout: r.timeout,
		}, chatKey)
		if err != nil {
			return PublicSettings{}, err
		}

		started := time.Now()

		accepts, known, usage, probed, err := chat.AcceptsImages(ctx)
		if probed {
			recordCall(WithCall(ctx, PurposeVisionProbe, uuid.Nil, uuid.Nil), r.recorder, RecordedCall{
				Kind:    kindChat,
				Model:   update.ChatModel,
				Usage:   usage,
				Latency: time.Since(started),
				Err:     err,
			})
		}

		if err != nil {
			slog.Info("vision check skipped", "err", err)
		} else if known && !accepts {
			update.Vision = false
		}
	}

	prev, err := r.store.Load(ctx)
	if err != nil {
		return PublicSettings{}, err
	}

	if err := r.store.Save(ctx, update); err != nil {
		return PublicSettings{}, err
	}

	if err := r.reload(ctx); err != nil {
		return PublicSettings{}, err
	}

	if prev.EmbeddingBaseURL != update.EmbeddingBaseURL || prev.EmbeddingModel != update.EmbeddingModel {
		r.mu.RLock()
		hook := r.onEmbeddingChange
		r.mu.RUnlock()

		if hook != nil {
			if err := hook(ctx); err != nil {
				return PublicSettings{}, err
			}
		}
	}

	return r.store.Public(ctx)
}

// Models lists chat, summary and embedding models from the current URLs. A
// failed endpoint yields an empty list for that side.
func (r *Runtime) Models(ctx context.Context) (chat, summary, embedding []string) {
	r.mu.RLock()
	settings := r.settings
	r.mu.RUnlock()
	chatKey := r.currentKey(ctx, r.store.ChatKey)
	summaryKey := r.currentKey(ctx, r.store.SummaryKey)
	embedKey := r.currentKey(ctx, r.store.EmbeddingKey)

	chatModels, err := ListModels(ctx, settings.ChatBaseURL, chatKey)
	if err != nil {
		slog.Info("list chat models failed", "err", err)

		chatModels = nil
	}

	summaryModels, err := ListModels(ctx, settings.SummaryBaseURL, summaryKey)
	if err != nil {
		slog.Info("list summary models failed", "err", err)

		summaryModels = nil
	}

	embedModels, err := ListModels(ctx, settings.EmbeddingBaseURL, embedKey)
	if err != nil {
		slog.Info("list embedding models failed", "err", err)

		embedModels = nil
	}

	return modelIDs(chatModels), modelIDs(summaryModels), modelIDs(embedModels)
}

// SetRecorder stores usage for later chat, embedding and vision-probe calls.
func (r *Runtime) SetRecorder(rec Recorder) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.recorder = rec
}

// Chat returns the current chat client, or nil when chat is not configured.
func (r *Runtime) Chat() Chat {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return wrapChat(r.chat, r.recorder, r.settings.ChatModel)
}

// Summary returns the current summary client, or nil when summaries are not configured.
func (r *Runtime) Summary() Chat {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return wrapChat(r.summary, r.recorder, r.settings.SummaryModel)
}

// Embedding returns the current embedding client, or nil when embeddings are not configured.
func (r *Runtime) Embedding() Embedder {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return wrapEmbedder(r.embed, r.recorder, r.settings.EmbeddingModel)
}

// ChatVision reports whether Settings currently send images to the chat model.
func (r *Runtime) ChatVision() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.settings.Vision
}

// ChatModel returns the current chat model name.
func (r *Runtime) ChatModel() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.settings.ChatModel
}

// SummaryModel returns the current summary model name.
func (r *Runtime) SummaryModel() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.settings.SummaryModel
}

// EmbeddingModel returns the current embedding model name.
func (r *Runtime) EmbeddingModel() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.settings.EmbeddingModel
}

// SetOnEmbeddingChange registers a callback run after the embedding URL or
// model changes in Settings.
func (r *Runtime) SetOnEmbeddingChange(fn func(context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.onEmbeddingChange = fn
}

// ProbeChat probes the current chat client.
func (r *Runtime) ProbeChat(ctx context.Context) error {
	chat := r.Chat()
	if chat == nil {
		return fmt.Errorf("%w: chat client is not configured", ErrUnavailable)
	}

	return chat.Probe(ctx)
}

// ProbeSummary probes the current summary client.
func (r *Runtime) ProbeSummary(ctx context.Context) error {
	summary := r.Summary()
	if summary == nil {
		return fmt.Errorf("%w: summary client is not configured", ErrUnavailable)
	}

	return summary.Probe(ctx)
}

// ProbeEmbedding probes the current embedding client.
func (r *Runtime) ProbeEmbedding(ctx context.Context) error {
	embed := r.Embedding()
	if embed == nil {
		return fmt.Errorf("%w: embedding client is not configured", ErrUnavailable)
	}

	return embed.Probe(ctx)
}

// ChatProbe adapts ProbeChat to the health Availability interface.
func (r *Runtime) ChatProbe() ProbeFunc {
	return r.ProbeChat
}

// SummaryProbe adapts ProbeSummary to the health Availability interface.
func (r *Runtime) SummaryProbe() ProbeFunc {
	return r.ProbeSummary
}

// EmbeddingProbe adapts ProbeEmbedding to the health Availability interface.
func (r *Runtime) EmbeddingProbe() ProbeFunc {
	return r.ProbeEmbedding
}

// ProbeFunc is a probe callback.
type ProbeFunc func(ctx context.Context) error

// Probe implements a health probe.
func (f ProbeFunc) Probe(ctx context.Context) error {
	return f(ctx)
}

func (r *Runtime) reload(ctx context.Context) error {
	settings, err := r.store.Load(ctx)
	if err != nil {
		return err
	}

	chatKey, err := r.store.ChatKey(ctx)
	if err != nil {
		return err
	}

	summaryKey, err := r.store.SummaryKey(ctx)
	if err != nil {
		return err
	}

	embedKey, err := r.store.EmbeddingKey(ctx)
	if err != nil {
		return err
	}

	var chat Chat

	if strings.TrimSpace(settings.ChatBaseURL) != "" {
		client, err := NewChat(ChatConfig{
			BaseURL: settings.ChatBaseURL,
			Model:   settings.ChatModel,
			Vision:  settings.Vision,
			Timeout: r.timeout,
		}, chatKey)
		if err != nil {
			return err
		}

		chat = client
	}

	var summary Chat

	if strings.TrimSpace(settings.SummaryBaseURL) != "" {
		client, err := NewChat(ChatConfig{
			BaseURL: settings.SummaryBaseURL,
			Model:   settings.SummaryModel,
			Vision:  false,
			Timeout: r.timeout,
		}, summaryKey)
		if err != nil {
			return err
		}

		summary = client
	}

	var embed Embedder

	if strings.TrimSpace(settings.EmbeddingBaseURL) != "" {
		client, err := NewEmbedding(EmbedConfig{
			BaseURL:    settings.EmbeddingBaseURL,
			Model:      settings.EmbeddingModel,
			Dimensions: r.dimensions,
		}, embedKey)
		if err != nil {
			return err
		}

		embed = client
	}

	r.mu.Lock()
	r.settings = settings
	r.chat = chat
	r.summary = summary
	r.embed = embed
	r.mu.Unlock()

	return nil
}

func (r *Runtime) currentKey(ctx context.Context, load func(context.Context) (string, error)) string {
	key, err := load(ctx)
	if err != nil {
		slog.Error("load inference key", "err", err)
		return ""
	}

	return key
}
