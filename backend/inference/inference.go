// Package inference talks to OpenAI-compatible chat completions and embeddings
// endpoints. The configured base URL may be a self-hosted server or OpenAI.
package inference

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
)

const (
	openAIHost = "api.openai.com"

	defaultProbeTTL     = 5 * time.Second
	defaultEmbedTimeout = time.Minute
)

// ErrUnavailable means the endpoint could not be reached or rejected the key.
// Callers should snooze rather than fail the job.
var ErrUnavailable = errors.New("inference unavailable")

// Usage is token accounting from a chat completion.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Kind is whether an embedding is for a search query or a stored document.
type Kind string

const (
	// KindQuery is a search query.
	KindQuery Kind = "query"
	// KindDocument is a stored memory or note chunk.
	KindDocument Kind = "document"
)

// Part is one piece of a multimodal chat message.
type Part struct {
	Type     string // text or image_url
	Text     string
	ImageURL string
}

// Message is one chat turn. Parts, when set, are sent instead of Text.
type Message struct {
	Role  string
	Text  string
	Parts []Part
}

// Chat is the constrained chat completions client.
type Chat interface {
	Plan(ctx context.Context, messages []Message, jsonSchema map[string]any) (raw string, reasoning string, usage Usage, err error)
	Probe(ctx context.Context) error
}

// Embedder turns texts into vectors of the configured dimension.
type Embedder interface {
	Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error)
	Probe(ctx context.Context) error
}

// APIKey chooses the key for a base URL. An endpoint-specific key wins. The
// OpenAI key is used only when the URL is OpenAI and no endpoint key is set.
func APIKey(baseURL, endpointKey, openAIKey string) string {
	if strings.TrimSpace(endpointKey) != "" {
		return endpointKey
	}
	u, err := url.Parse(baseURL)
	if err == nil && strings.EqualFold(u.Hostname(), openAIHost) {
		return openAIKey
	}
	return ""
}

func newSDK(baseURL, apiKey string, timeout time.Duration) openai.Client {
	return openai.NewClient(
		option.WithBaseURL(strings.TrimRight(baseURL, "/")),
		option.WithMaxRetries(0),
		option.WithRequestTimeout(timeout),
		// Empty so the SDK does not inherit OPENAI_API_KEY for a URL that
		// should not receive it. The key, when set, is added by the HTTP
		// client: openai-go v4 refuses to attach credentials to remote HTTP.
		option.WithAPIKey(""),
		option.WithHTTPClient(&http.Client{
			Timeout:   timeout,
			Transport: bearerTransport{key: apiKey, next: http.DefaultTransport},
		}),
	)
}

// bearerTransport adds the endpoint key after the SDK has applied its own
// credential rules. Those rules allow unauthenticated HTTP and reject a key
// on remote HTTP, including Docker and tailnet hostnames.
type bearerTransport struct {
	key  string
	next http.RoundTripper
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	if t.key == "" {
		return next.RoundTrip(req)
	}
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+t.key)
	return next.RoundTrip(clone)
}

func wrapUnavailable(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrUnavailable) {
		return err
	}
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == 401 || apiErr.StatusCode == 403 {
			return fmt.Errorf("%w: %s", ErrUnavailable, apiErr.Message)
		}
		return err
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return fmt.Errorf("%w: %s", ErrUnavailable, err)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("%w: %s", ErrUnavailable, err)
	}
	msg := err.Error()
	if strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "network is unreachable") {
		return fmt.Errorf("%w: %s", ErrUnavailable, err)
	}
	return err
}

func probeModels(ctx context.Context, sdk openai.Client) error {
	if _, err := sdk.Models.List(ctx); err != nil {
		return wrapUnavailable(fmt.Errorf("probe models: %w", err))
	}
	return nil
}
