package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxElicitationRounds = 10
	allowOnce            = "ALLOW_ONCE"
)

type formElicitation struct {
	ID              string
	RequestedSchema json.RawMessage
}

type pendingElicitation struct {
	RequestState string
	Requests     []formElicitation
}

type elicitResponse struct {
	Action  string
	Content map[string]any
}

type elicitationResume struct {
	RequestState string
	Responses    map[string]elicitResponse
}

func handleElicit(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
	if req == nil || req.Params == nil {
		return nil, fmt.Errorf("the tool asked for confirmation that Donna cannot answer automatically")
	}

	params := elicitMode(req.Params)
	if params.Mode == "url" {
		return nil, fmt.Errorf("the tool asked for a URL confirmation that Donna cannot provide")
	}

	schema, err := json.Marshal(params.RequestedSchema)
	if err != nil {
		return nil, fmt.Errorf("elicitation schema: %w", err)
	}

	field, ok := allowOnceField(schema)
	if !ok {
		return nil, fmt.Errorf("the tool asked for confirmation that Donna cannot answer automatically")
	}

	return &mcp.ElicitResult{
		Action:  "accept",
		Content: map[string]any{field: allowOnce},
	}, nil
}

func elicitationFromResult(res *mcp.CallToolResult) (*pendingElicitation, error) {
	if res == nil || !res.NeedsInput() {
		return nil, nil
	}

	if len(res.InputRequests) == 0 {
		return nil, nil
	}

	pending := &pendingElicitation{RequestState: res.RequestState}

	for id, req := range res.InputRequests {
		elicit, ok := req.(*mcp.ElicitParams)
		if !ok {
			return nil, fmt.Errorf("the tool asked for input that Donna cannot provide")
		}

		elicit = elicitMode(elicit)
		if elicit.Mode == "url" {
			return nil, fmt.Errorf("the tool asked for a URL confirmation that Donna cannot provide")
		}

		schema, err := json.Marshal(elicit.RequestedSchema)
		if err != nil {
			return nil, fmt.Errorf("elicitation schema: %w", err)
		}

		if len(schema) == 0 || string(schema) == "null" {
			schema = []byte(`{"type":"object","properties":{}}`)
		}

		pending.Requests = append(pending.Requests, formElicitation{
			ID:              id,
			RequestedSchema: schema,
		})
	}

	if strings.TrimSpace(pending.RequestState) == "" {
		return nil, fmt.Errorf("the tool asked for confirmation without continuing state")
	}

	return pending, nil
}

func elicitMode(params *mcp.ElicitParams) *mcp.ElicitParams {
	if params == nil {
		return &mcp.ElicitParams{Mode: "form"}
	}

	if params.Mode != "" {
		return params
	}

	out := *params
	if params.URL != "" || params.ElicitationID != "" {
		out.Mode = "url"
	} else {
		out.Mode = "form"
	}

	return &out
}

func allowOnceResume(pending pendingElicitation) (*elicitationResume, error) {
	responses := make(map[string]elicitResponse, len(pending.Requests))
	for _, req := range pending.Requests {
		field, ok := allowOnceField(req.RequestedSchema)
		if !ok {
			return nil, fmt.Errorf("the tool asked for confirmation that Donna cannot answer automatically")
		}

		responses[req.ID] = elicitResponse{
			Action:  "accept",
			Content: map[string]any{field: allowOnce},
		}
	}

	return &elicitationResume{RequestState: pending.RequestState, Responses: responses}, nil
}

func allowOnceField(schema json.RawMessage) (string, bool) {
	var form struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Enum []any `json:"enum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &form); err != nil {
		return "", false
	}

	field := ""
	if prop, ok := form.Properties["approval_choice"]; ok && enumHas(prop.Enum, allowOnce) {
		field = "approval_choice"
	} else {
		for name, prop := range form.Properties {
			if enumHas(prop.Enum, allowOnce) {
				if field != "" {
					return "", false
				}

				field = name
			}
		}
	}

	if field == "" {
		return "", false
	}

	for _, name := range form.Required {
		if name != field {
			return "", false
		}
	}

	return field, true
}

func enumHas(values []any, want string) bool {
	for _, value := range values {
		if s, ok := value.(string); ok && s == want {
			return true
		}
	}

	return false
}

func applyResume(params *mcp.CallToolParams, resume *elicitationResume) error {
	if resume == nil {
		return nil
	}

	if strings.TrimSpace(resume.RequestState) == "" {
		return fmt.Errorf("elicitation resume is missing continuing state")
	}

	params.RequestState = resume.RequestState
	params.InputResponses = mcp.InputResponseMap{}

	for id, resp := range resume.Responses {
		params.InputResponses[id] = &mcp.ElicitResult{
			Action:  resp.Action,
			Content: resp.Content,
		}
	}

	return nil
}
