package inference

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/openai/openai-go/v4"
)

// prefixes holds the query and document prefixes for an embedding model.
// Changing models is one edit here. Models missing from the table are unprefixed.
var prefixes = map[string]struct {
	query    string
	document string
}{
	"embeddinggemma-300m": {
		query:    "task: search result | query: ",
		document: "title: none | text: ",
	},
}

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

// Embed returns one vector per text. kind selects the model's query or document prefix.
func (c *EmbeddingClient) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	if len(texts) == 0 {
		return [][]float32{}, nil
	}

	if kind != KindQuery && kind != KindDocument {
		return nil, fmt.Errorf("embedding kind must be query or document")
	}

	input := applyPrefixes(c.model, texts, kind)

	params := openai.EmbeddingNewParams{
		Model: c.model,
		Input: openai.EmbeddingNewParamsInputUnion{OfArrayOfStrings: input},
	}
	if requestsDimensions(c.model) {
		params.Dimensions = openai.Int(int64(c.dimensions))
	}

	resp, err := c.sdk.Embeddings.New(ctx, params)
	if err != nil {
		return nil, wrapUnavailable(fmt.Errorf("embeddings: %w", err))
	}

	if len(resp.Data) != len(texts) {
		return nil, fmt.Errorf("embeddings: got %d vectors, want %d", len(resp.Data), len(texts))
	}

	out := make([][]float32, len(texts))
	for _, item := range resp.Data {
		if item.Index < 0 || int(item.Index) >= len(out) {
			return nil, fmt.Errorf("embeddings: index %d out of range", item.Index)
		}

		vec := item.Embedding.AsFloatArray()
		if len(vec) != c.dimensions {
			return nil, fmt.Errorf("embeddings: got %d dimensions, want %d", len(vec), c.dimensions)
		}

		converted := make([]float32, len(vec))
		for i, v := range vec {
			converted[i] = float32(v)
		}

		out[item.Index] = converted
	}

	for i, vec := range out {
		if vec == nil {
			return nil, fmt.Errorf("embeddings: missing vector %d", i)
		}
	}

	return out, nil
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

func applyPrefixes(model string, texts []string, kind Kind) []string {
	p, ok := prefixes[model]
	if !ok {
		return texts
	}

	prefix := p.document
	if kind == KindQuery {
		prefix = p.query
	}

	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = prefix + text
	}

	return out
}

func requestsDimensions(model string) bool {
	return strings.HasPrefix(model, "text-embedding-")
}
