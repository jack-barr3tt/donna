package inference

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/openai/openai-go/v4"
)

// EmbeddingClient embeds texts at one base URL.
type EmbeddingClient struct {
	model      string
	dimensions int
	sdk        openai.Client

	probeMu  sync.Mutex
	probeAt  time.Time
	probeErr error
	probeTTL time.Duration
}

// EmbedConfig is one embedding endpoint. Base URL and model come from Settings.
type EmbedConfig struct {
	BaseURL    string
	Model      string
	Dimensions int
}

// NewEmbedding returns an embedding client for cfg.BaseURL. apiKey is sent when non-empty.
func NewEmbedding(cfg EmbedConfig, apiKey string) (*EmbeddingClient, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("embedding base_url is required")
	}

	return &EmbeddingClient{
		model:      cfg.Model,
		dimensions: cfg.Dimensions,
		sdk:        newSDK(cfg.BaseURL, apiKey, defaultEmbedTimeout),
		probeTTL:   defaultProbeTTL,
	}, nil
}

// Embed returns one vector per text and the provider token usage.
func (c *EmbeddingClient) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, Usage, error) {
	if len(texts) == 0 {
		return [][]float32{}, Usage{}, nil
	}

	if kind != KindQuery && kind != KindDocument {
		return nil, Usage{}, fmt.Errorf("embedding kind must be query or document")
	}

	params := openai.EmbeddingNewParams{
		Model: c.model,
		Input: openai.EmbeddingNewParamsInputUnion{OfArrayOfStrings: texts},
	}
	if requestsDimensions(c.model) {
		params.Dimensions = openai.Int(int64(c.dimensions))
	}

	resp, err := c.sdk.Embeddings.New(ctx, params)
	if err != nil {
		return nil, Usage{}, wrapUnavailable(fmt.Errorf("embeddings: %w", err))
	}

	usage := Usage{
		PromptTokens: int(resp.Usage.PromptTokens),
		TotalTokens:  int(resp.Usage.TotalTokens),
	}

	if len(resp.Data) != len(texts) {
		return nil, usage, fmt.Errorf("embeddings: got %d vectors, want %d", len(resp.Data), len(texts))
	}

	out := make([][]float32, len(texts))
	for _, item := range resp.Data {
		if item.Index < 0 || int(item.Index) >= len(out) {
			return nil, usage, fmt.Errorf("embeddings: index %d out of range", item.Index)
		}

		vec := item.Embedding.AsFloatArray()
		if len(vec) != c.dimensions {
			return nil, usage, fmt.Errorf("embeddings: got %d dimensions, want %d", len(vec), c.dimensions)
		}

		converted := make([]float32, len(vec))
		for i, v := range vec {
			converted[i] = float32(v)
		}

		out[item.Index] = converted
	}

	for i, vec := range out {
		if vec == nil {
			return nil, usage, fmt.Errorf("embeddings: missing vector %d", i)
		}
	}

	return out, usage, nil
}

// Probe reports whether the embedding endpoint is reachable. The result is cached briefly.
func (c *EmbeddingClient) Probe(ctx context.Context) error {
	c.probeMu.Lock()
	defer c.probeMu.Unlock()

	if !c.probeAt.IsZero() && time.Since(c.probeAt) < c.probeTTL {
		return c.probeErr
	}

	err := c.probeOnce(ctx)
	c.probeAt = time.Now()
	c.probeErr = err

	return err
}

func (c *EmbeddingClient) probeOnce(ctx context.Context) error {
	return probeModels(ctx, c.sdk)
}

func requestsDimensions(model string) bool {
	return strings.HasPrefix(model, "text-embedding-")
}
