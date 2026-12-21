package inference

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jack-barr3tt/donna/backend/config"
)

func TestLocalChatJSONSchemaReasoningAndImages(t *testing.T) {
	var got chatCapture
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"bonsai-27b","object":"model","created":1,"owned_by":"local"}]}`))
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
				"model":"bonsai-27b",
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

	client, err := NewChat(config.LLM{
		BaseURL: srv.URL + "/v1",
		Model:   "bonsai-27b",
		Timeout: time.Minute,
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ok": map[string]any{"type": "boolean"},
		},
		"required": []any{"ok"},
	}
	raw, reasoning, usage, err := client.Plan(context.Background(), []Message{
		{Role: "user", Parts: []Part{
			{Type: "text", Text: "what is this"},
			{Type: "image_url", ImageURL: "data:image/png;base64,abc"},
		}},
	}, schema)
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"ok":true}` {
		t.Fatalf("raw = %q", raw)
	}
	if reasoning != "think step" {
		t.Fatalf("reasoning = %q", reasoning)
	}
	if usage.TotalTokens != 5 {
		t.Fatalf("usage = %+v", usage)
	}
	if got.auth != "" {
		t.Fatalf("local request sent Authorization %q", got.auth)
	}

	rf, _ := got.raw["response_format"].(map[string]any)
	if rf["type"] != "json_schema" {
		t.Fatalf("response_format = %#v", got.raw["response_format"])
	}
	js, _ := rf["json_schema"].(map[string]any)
	sentSchema, _ := js["schema"].(map[string]any)
	if sentSchema["type"] != "object" {
		t.Fatalf("schema = %#v", js)
	}

	messages, _ := got.raw["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", got.raw["messages"])
	}
	msg, _ := messages[0].(map[string]any)
	parts, _ := msg["content"].([]any)
	if len(parts) != 2 {
		t.Fatalf("content parts = %#v", msg["content"])
	}
	image, _ := parts[1].(map[string]any)
	if image["type"] != "image_url" {
		t.Fatalf("image part = %#v", image)
	}
	imageURL, _ := image["image_url"].(map[string]any)
	if imageURL["url"] != "data:image/png;base64,abc" {
		t.Fatalf("image url = %#v", imageURL)
	}

	if err := client.Probe(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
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
			"model":"bonsai-27b",
			"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{}"}}],
			"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
		}`))
	}))
	t.Cleanup(srv.Close)

	client, err := NewChat(config.LLM{
		BaseURL: srv.URL + "/v1",
		Model:   "bonsai-27b",
		Timeout: time.Minute,
	}, "local-server-key")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := client.Plan(context.Background(), []Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer local-server-key" {
		t.Fatalf("Authorization = %q", auth)
	}
}

func TestAPIKeySelection(t *testing.T) {
	if got := APIKey("https://api.openai.com/v1", "", "openai-key"); got != "openai-key" {
		t.Fatalf("openai url key = %q", got)
	}
	if got := APIKey("http://inference:8080/v1", "local-key", "openai-key"); got != "local-key" {
		t.Fatalf("endpoint key = %q", got)
	}
	if got := APIKey("http://inference:8080/v1", "", "openai-key"); got != "" {
		t.Fatalf("local url should not receive the OpenAI key, got %q", got)
	}
}

func TestOpenAIChatSendsKeyAndSchema(t *testing.T) {
	var auth string
	var sawSchema bool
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

	client, err := NewChat(config.LLM{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-test",
		Timeout: time.Minute,
	}, "test-openai-key")
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = client.Plan(context.Background(), []Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer test-openai-key" {
		t.Fatalf("Authorization = %q", auth)
	}
	if !sawSchema {
		t.Fatal("JSON schema was not sent")
	}
	if err := client.Probe(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
}

func TestOpenAIUnauthorizedIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"bad key","type":"invalid_request_error"}}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	client, err := NewChat(config.LLM{
		BaseURL: srv.URL + "/v1",
		Model:   "gpt-test",
		Timeout: time.Minute,
	}, "bad-key")
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = client.Plan(context.Background(), []Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Plan error = %v, want ErrUnavailable", err)
	}
	if err := client.Probe(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Probe error = %v, want ErrUnavailable", err)
	}
}

func TestConnectionRefusedIsUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	client, err := NewChat(config.LLM{
		BaseURL: "http://" + addr + "/v1",
		Model:   "bonsai-27b",
		Timeout: time.Second,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = client.Plan(context.Background(), []Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Plan error = %v, want ErrUnavailable", err)
	}
	if err := client.Probe(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Probe error = %v, want ErrUnavailable", err)
	}
}

func TestRealConstrainedCall(t *testing.T) {
	base := os.Getenv("DONNA_TEST_LLM_URL")
	if base == "" {
		t.Skip("DONNA_TEST_LLM_URL not set")
	}
	model := os.Getenv("DONNA_TEST_LLM_MODEL")
	if model == "" {
		model = "bonsai-27b"
	}
	client, err := NewChat(config.LLM{
		BaseURL: base,
		Model:   model,
		Timeout: 2 * time.Minute,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _, _, err := client.Plan(context.Background(), []Message{
		{Role: "user", Text: `Reply with JSON {"ok":true} and nothing else.`},
	}, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ok": map[string]any{"type": "boolean"},
		},
		"required":             []any{"ok"},
		"additionalProperties": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("raw %q: %v", raw, err)
	}
}

type chatCapture struct {
	raw  map[string]any
	auth string
}
