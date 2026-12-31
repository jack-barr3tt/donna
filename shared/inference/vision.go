package inference

import (
	"context"
	"errors"
	"strings"

	"github.com/openai/openai-go/v4"
)

// 1x1 PNG used only to ask whether a chat model accepts image parts.
const tinyPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

// AcceptsImages reports whether the configured chat model can take image input.
// known is false when the endpoint is down or the result is inconclusive.
// probed is true when a chat completion was sent, and usage is that call's tokens.
func (c *Client) AcceptsImages(ctx context.Context) (accepts bool, known bool, usage Usage, probed bool, err error) {
	models, listErr := listModelsSDK(ctx, c.sdk)
	if listErr == nil {
		for _, model := range models {
			if model.ID == c.model && model.Vision != nil {
				return *model.Vision, true, Usage{}, false, nil
			}
		}
	}

	ok, probeKnown, usage, probeErr := c.probeVision(ctx)
	if probeErr != nil {
		if listErr != nil {
			return false, false, usage, true, listErr
		}

		return false, false, usage, true, probeErr
	}

	return ok, probeKnown, usage, true, nil
}

func listModelsSDK(ctx context.Context, sdk openai.Client) ([]ListedModel, error) {
	pager := sdk.Models.ListAutoPaging(ctx)

	var out []ListedModel

	for pager.Next() {
		model := pager.Current()
		if strings.TrimSpace(model.ID) == "" {
			continue
		}

		out = append(out, ListedModel{ID: model.ID, Vision: visionHint(model)})
	}

	if err := pager.Err(); err != nil {
		return nil, wrapUnavailable(err)
	}

	return out, nil
}

func (c *Client) probeVision(ctx context.Context) (bool, bool, Usage, error) {
	resp, err := c.sdk.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model:     c.model,
		MaxTokens: openai.Int(1),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.UserMessage([]openai.ChatCompletionContentPartUnionParam{
				openai.TextContentPart("ok"),
				openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{URL: tinyPNG}),
			}),
		},
	})

	var usage Usage
	if resp != nil {
		usage = chatUsage(resp.Usage)
	}

	if err == nil {
		return true, true, usage, nil
	}

	wrapped := wrapUnavailable(err)
	if errors.Is(wrapped, ErrUnavailable) {
		return false, false, usage, wrapped
	}

	if imageRejected(err) {
		return false, true, usage, nil
	}

	return false, false, usage, nil
}

func imageRejected(err error) bool {
	msg := strings.ToLower(err.Error())

	var apiErr *openai.Error
	if errors.As(err, &apiErr) && apiErr != nil {
		msg += " " + strings.ToLower(apiErr.Message) + " " + strings.ToLower(apiErr.RawJSON())
	}

	for _, needle := range []string{
		"image",
		"vision",
		"multimodal",
		"does not support",
		"unsupported content",
		"invalid content type",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}

	return false
}
