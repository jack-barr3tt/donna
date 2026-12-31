package inference_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/inference"
)

func TestChatJSONSchemaReasoningAndImages(t *testing.T) {
	var got chatThread

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"chat-model","object":"model","created":1,"owned_by":"local"}]}`))
		case r.URL.Path == "/v1/chat/completions" && r.Method == http.MethodPost:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
				http.Error(w, "bad", 500)

				return
			}

			if err := json.Unmarshal(body, &got.raw); err != nil {
				t.Errorf("decode request: %v", err)
			}

			got.auth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id":"chatcmpl-test",
				"object":"chat.completion",
				"created":1,
				"model":"chat-model",
				"choices":[{
					"index":0,
					"finish_reason":"stop",
					"message":{
						"role":"assistant",
						"content":"{\"ok\":true}",
						"reasoning_content":"think step"
					}
				}],
				"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: srv.URL + "/v1",
		Model:   "chat-model",
		Timeout: time.Minute,
	}, "")
	require.NoError(t, err)

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ok": map[string]any{"type": "boolean"},
		},
		"required": []any{"ok"},
	}
	raw, reasoning, usage, err := client.Plan(context.Background(), []inference.Message{
		{Role: "user", Parts: []inference.Part{
			{Type: "text", Text: "what is this"},
			{Type: "image_url", ImageURL: "data:image/png;base64,abc"},
		}},
	}, schema)
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, raw)
	assert.Equal(t, "think step", reasoning)
	assert.Equal(t, 5, usage.TotalTokens)
	assert.Empty(t, got.auth)

	rf, _ := got.raw["response_format"].(map[string]any)
	assert.Equal(t, "json_schema", rf["type"])
	js, _ := rf["json_schema"].(map[string]any)
	assert.Equal(t, true, js["strict"])
	sentSchema, _ := js["schema"].(map[string]any)
	assert.Equal(t, "object", sentSchema["type"])

	messages, _ := got.raw["messages"].([]any)
	require.Len(t, messages, 1)
	msg, _ := messages[0].(map[string]any)
	parts, _ := msg["content"].([]any)
	require.Len(t, parts, 2)
	image, _ := parts[1].(map[string]any)
	assert.Equal(t, "image_url", image["type"])
	imageURL, _ := image["image_url"].(map[string]any)
	assert.Equal(t, "data:image/png;base64,abc", imageURL["url"])

	require.NoError(t, client.Probe(context.Background()))
}

func TestHTTPChatSendsAPIKey(t *testing.T) {
	var auth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))

			return
		}

		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-test",
			"object":"chat.completion",
			"created":1,
			"model":"chat-model",
			"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{}"}}],
			"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
		}`))
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: srv.URL + "/v1",
		Model:   "chat-model",
		Timeout: time.Minute,
	}, "local-server-key")
	require.NoError(t, err)
	_, _, _, err = client.Plan(context.Background(), []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.NoError(t, err)
	assert.Equal(t, "Bearer local-server-key", auth)
}

func TestOpenAIChatSendsKeyAndSchema(t *testing.T) {
	var (
		auth      string
		sawSchema bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch {
		case r.URL.Path == "/models" || r.URL.Path == "/v1/models":
			if auth != "Bearer test-openai-key" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"gpt-test","object":"model","created":1,"owned_by":"openai"}]}`))
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}

			rf, _ := body["response_format"].(map[string]any)
			sawSchema = rf["type"] == "json_schema"

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id":"chatcmpl-test",
				"object":"chat.completion",
				"created":1,
				"model":"gpt-test",
				"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{}"}}],
				"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-test",
		Timeout: time.Minute,
	}, "test-openai-key")
	require.NoError(t, err)
	_, _, _, err = client.Plan(context.Background(), []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.NoError(t, err)
	assert.Equal(t, "Bearer test-openai-key", auth)
	assert.True(t, sawSchema)
	require.NoError(t, client.Probe(context.Background()))
}

func TestOpenAIUnauthorizedIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"bad key","type":"invalid_request_error"}}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-test",
		Timeout: time.Minute,
	}, "bad-key")
	require.NoError(t, err)
	_, _, _, err = client.Plan(context.Background(), []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.ErrorIs(t, err, inference.ErrUnavailable)
	require.ErrorIs(t, client.Probe(context.Background()), inference.ErrUnavailable)
}

func TestRateLimitIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		http.Error(w, `{"error":{"message":"rate limited","type":"rate_limit_error"}}`, http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-test",
		Timeout: time.Minute,
	}, "key")
	require.NoError(t, err)
	_, _, _, err = client.Plan(context.Background(), []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.ErrorIs(t, err, inference.ErrUnavailable)

	var retryAfter *inference.RetryAfterError
	require.ErrorAs(t, err, &retryAfter)
	assert.Equal(t, 120*time.Second, retryAfter.After)
}

func TestConnectionRefusedIsUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := ln.Addr().String()
	require.NoError(t, ln.Close())

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: "http://" + addr + "/v1",
		Model:   "chat-model",
		Timeout: time.Second,
	}, "")
	require.NoError(t, err)
	_, _, _, err = client.Plan(context.Background(), []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.ErrorIs(t, err, inference.ErrUnavailable)
	require.ErrorIs(t, client.Probe(context.Background()), inference.ErrUnavailable)
}

func TestRealConstrainedCall(t *testing.T) {
	base := os.Getenv("DONNA_TEST_LLM_URL")
	if base == "" {
		t.Skip("DONNA_TEST_LLM_URL not set")
	}

	model := os.Getenv("DONNA_TEST_LLM_MODEL")
	if model == "" {
		t.Skip("DONNA_TEST_LLM_MODEL not set")
	}

	client, err := inference.NewChat(inference.ChatConfig{
		BaseURL: base,
		Model:   model,
		Timeout: 2 * time.Minute,
	}, "")
	require.NoError(t, err)
	raw, _, _, err := client.Plan(context.Background(), []inference.Message{
		{Role: "user", Text: `Reply with JSON {"ok":true} and nothing else.`},
	}, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ok": map[string]any{"type": "boolean"},
		},
		"required":             []any{"ok"},
		"additionalProperties": false,
	})
	require.NoError(t, err)

	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &parsed), "raw %q", raw)
}

type chatThread struct {
	raw  map[string]any
	auth string
}
