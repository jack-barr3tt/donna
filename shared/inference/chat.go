package inference

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/packages/respjson"
	"github.com/openai/openai-go/v4/shared"
)

// Client is a chat completions client for one base URL.
type Client struct {
	model string
	sdk   openai.Client

	probeMu  sync.Mutex
	probeAt  time.Time
	probeErr error
	probeTTL time.Duration
}

// ChatConfig is one chat endpoint. Base URL, model and vision come from Settings.
type ChatConfig struct {
	BaseURL string
	Model   string
	Vision  bool
	Timeout time.Duration
}

// NewChat returns a chat client for cfg.BaseURL. apiKey is sent when non-empty.
func NewChat(cfg ChatConfig, apiKey string) (*Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("chat base_url is required")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}

	return &Client{
		model:    cfg.Model,
		sdk:      newSDK(cfg.BaseURL, apiKey, timeout),
		probeTTL: defaultProbeTTL,
	}, nil
}

// Plan sends messages with JSON-schema constrained decoding and returns the
// raw JSON, any reasoning text, and token usage.
func (c *Client) Plan(ctx context.Context, messages []Message, jsonSchema map[string]any) (string, string, Usage, error) {
	params, err := chatParams(c.model, messages, jsonSchema)
	if err != nil {
		return "", "", Usage{}, err
	}

	resp, err := c.sdk.Chat.Completions.New(ctx, params)
	if err != nil {
		return "", "", Usage{}, wrapUnavailable(fmt.Errorf("chat completions: %w", err))
	}

	if len(resp.Choices) == 0 {
		return "", "", Usage{}, fmt.Errorf("chat completions: empty choices")
	}

	msg := resp.Choices[0].Message
	usage := chatUsage(resp.Usage)

	return msg.Content, reasoningText(msg), usage, nil
}

// Probe reports whether the chat endpoint is reachable. The result is cached briefly.
func (c *Client) Probe(ctx context.Context) error {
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

func (c *Client) probeOnce(ctx context.Context) error {
	return probeModels(ctx, c.sdk)
}

func chatParams(model string, messages []Message, jsonSchema map[string]any) (openai.ChatCompletionNewParams, error) {
	converted := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	for i, msg := range messages {
		u, err := toSDKMessage(msg)
		if err != nil {
			return openai.ChatCompletionNewParams{}, fmt.Errorf("message %d: %w", i, err)
		}

		converted = append(converted, u)
	}

	schema := jsonSchema
	if schema == nil {
		schema = map[string]any{"type": "object"}
	}

	return openai.ChatCompletionNewParams{
		Model:    model,
		Messages: converted,
		ResponseFormat: openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:   "donna_response",
					Schema: schema,
					Strict: openai.Bool(true),
				},
			},
		},
	}, nil
}

func toSDKMessage(msg Message) (openai.ChatCompletionMessageParamUnion, error) {
	role := strings.ToLower(strings.TrimSpace(msg.Role))
	if len(msg.Parts) == 0 {
		switch role {
		case "system":
			return openai.SystemMessage(msg.Text), nil
		case "assistant":
			return openai.AssistantMessage(msg.Text), nil
		case "user", "":
			return openai.UserMessage(msg.Text), nil
		default:
			return openai.ChatCompletionMessageParamUnion{}, fmt.Errorf("unsupported role %q", msg.Role)
		}
	}

	if role != "user" && role != "" {
		return openai.ChatCompletionMessageParamUnion{}, fmt.Errorf("multipart content is only supported on user messages")
	}

	parts := make([]openai.ChatCompletionContentPartUnionParam, 0, len(msg.Parts))
	for _, part := range msg.Parts {
		switch part.Type {
		case "text", "":
			parts = append(parts, openai.TextContentPart(part.Text))
		case "image_url":
			if strings.TrimSpace(part.ImageURL) == "" {
				return openai.ChatCompletionMessageParamUnion{}, fmt.Errorf("image_url part is missing url")
			}

			parts = append(parts, openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{
				URL: part.ImageURL,
			}))
		default:
			return openai.ChatCompletionMessageParamUnion{}, fmt.Errorf("unsupported content part %q", part.Type)
		}
	}

	return openai.UserMessage(parts), nil
}

func chatUsage(got openai.CompletionUsage) Usage {
	return Usage{
		PromptTokens:     int(got.PromptTokens),
		CompletionTokens: int(got.CompletionTokens),
		TotalTokens:      int(got.TotalTokens),
		CachedTokens:     int(got.PromptTokensDetails.CachedTokens),
		ReasoningTokens:  int(got.CompletionTokensDetails.ReasoningTokens),
	}
}

func reasoningText(msg openai.ChatCompletionMessage) string {
	for _, key := range []string{"reasoning_content", "reasoning"} {
		if text := extraString(msg.JSON.ExtraFields, key); text != "" {
			return text
		}
	}

	return ""
}

func extraString(fields map[string]respjson.Field, key string) string {
	field, ok := fields[key]
	if !ok || field.Raw() == "" || field.Raw() == "null" {
		return ""
	}

	var s string
	if err := json.Unmarshal([]byte(field.Raw()), &s); err == nil {
		return s
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(field.Raw()), &obj); err == nil {
		for _, nested := range []string{"content", "text", "summary"} {
			if v, ok := obj[nested].(string); ok && v != "" {
				return v
			}
		}
	}

	return ""
}
