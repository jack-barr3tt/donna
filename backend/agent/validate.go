package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/jack-barr3tt/donna/backend/agentcontract"
	"github.com/jack-barr3tt/donna/backend/tools"
)

type turn struct {
	Kind      string
	Summary   string
	Calls     []turnCall
	Questions []turnQuestion
}

type turnQuestion struct {
	ID      string
	Prompt  string
	Kind    string
	Options []turnOption
}

type turnOption struct {
	ID    string
	Label string
	URL   string
}

type turnCall struct {
	Server    string
	Tool      string
	Arguments json.RawMessage
	Summary   string
}

type rawTurn struct {
	Kind      string          `json:"kind"`
	Calls     json.RawMessage `json:"calls"`
	Summary   json.RawMessage `json:"summary"`
	Questions json.RawMessage `json:"questions"`
}

type rawCall struct {
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Summary   json.RawMessage `json:"summary"`
}

type validateOpts struct {
	allowCalls   bool
	maxPureCalls int
	maxPlanCalls int
	maxQuestions int
	tools        []tools.Tool
	doneCalls    []agentcontract.Call
}

func parseTurn(raw string) (turn, []string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return turn{}, []string{"output is empty"}
	}

	var decoded rawTurn
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return turn{}, []string{"output is not valid JSON"}
	}

	out := turn{Kind: strings.TrimSpace(decoded.Kind)}
	if out.Kind == "" {
		return turn{}, []string{"kind is required"}
	}

	summary, err := decodeNullableString(decoded.Summary)
	if err != nil {
		return turn{}, []string{"summary must be a string or null"}
	}

	out.Summary = summary

	if len(decoded.Calls) > 0 && string(decoded.Calls) != "null" {
		var calls []rawCall
		if err := json.Unmarshal(decoded.Calls, &calls); err != nil {
			return turn{}, []string{"calls must be an array"}
		}

		for i, call := range calls {
			parsed, errs := parseCall(i, call)
			if len(errs) > 0 {
				return turn{}, errs
			}

			out.Calls = append(out.Calls, parsed)
		}
	}

	if len(decoded.Questions) > 0 && string(decoded.Questions) != "null" {
		questions, errs := parseQuestions(decoded.Questions)
		if len(errs) > 0 {
			return turn{}, errs
		}

		out.Questions = questions
	}

	return out, nil
}

type rawQuestion struct {
	ID      string          `json:"id"`
	Prompt  string          `json:"prompt"`
	Kind    string          `json:"kind"`
	Options json.RawMessage `json:"options"`
}

type rawOption struct {
	ID    string          `json:"id"`
	Label string          `json:"label"`
	URL   json.RawMessage `json:"url"`
}

func parseQuestions(raw json.RawMessage) ([]turnQuestion, []string) {
	var decoded []rawQuestion
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, []string{"questions must be an array"}
	}

	out := make([]turnQuestion, 0, len(decoded))
	for i, item := range decoded {
		question := turnQuestion{
			ID:     strings.TrimSpace(item.ID),
			Prompt: strings.TrimSpace(item.Prompt),
			Kind:   strings.TrimSpace(item.Kind),
		}
		if len(item.Options) > 0 && string(item.Options) != "null" {
			var options []rawOption
			if err := json.Unmarshal(item.Options, &options); err != nil {
				return nil, []string{fmt.Sprintf("questions[%d].options must be an array", i)}
			}

			for j, option := range options {
				url, err := decodeNullableString(option.URL)
				if err != nil {
					return nil, []string{fmt.Sprintf("questions[%d].options[%d].url must be a string or null", i, j)}
				}

				question.Options = append(question.Options, turnOption{
					ID:    strings.TrimSpace(option.ID),
					Label: strings.TrimSpace(option.Label),
					URL:   url,
				})
			}
		}

		out = append(out, question)
	}

	return out, nil
}

func parseCall(i int, call rawCall) (turnCall, []string) {
	args, err := decodeArguments(call.Arguments)
	if err != nil {
		return turnCall{}, []string{fmt.Sprintf("calls[%d].arguments: %s", i, err.Error())}
	}

	summary, err := decodeNullableString(call.Summary)
	if err != nil {
		return turnCall{}, []string{fmt.Sprintf("calls[%d].summary must be a string or null", i)}
	}

	return turnCall{
		Server:    strings.TrimSpace(call.Server),
		Tool:      strings.TrimSpace(call.Tool),
		Arguments: args,
		Summary:   summary,
	}, nil
}

func decodeArguments(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("arguments is required")
	}

	if raw[0] == '"' {
		var encoded string
		if err := json.Unmarshal(raw, &encoded); err != nil {
			return nil, fmt.Errorf("arguments must be a JSON-encoded string")
		}

		encoded = strings.TrimSpace(encoded)
		if encoded == "" {
			return nil, fmt.Errorf("arguments is empty")
		}

		if !json.Valid([]byte(encoded)) {
			return nil, fmt.Errorf("arguments is not valid JSON")
		}

		return json.RawMessage(encoded), nil
	}

	if raw[0] == '{' {
		return raw, nil
	}

	return nil, fmt.Errorf("arguments must be a JSON-encoded object")
}

func decodeNullableString(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}

	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}

	return strings.TrimSpace(s), nil
}

func validateTurn(parsed turn, opt validateOpts) []string {
	var errs []string

	switch parsed.Kind {
	case kindCalls:
		if !opt.allowCalls {
			errs = append(errs, "calls is not allowed now")
		}

		if parsed.Summary != "" {
			errs = append(errs, "calls cannot include a summary")
		}

		if len(parsed.Calls) == 0 {
			errs = append(errs, "calls must contain at least one call")
		}

		if opt.maxPureCalls > 0 && len(parsed.Calls) > opt.maxPureCalls {
			errs = append(errs, fmt.Sprintf("calls exceeds max_pure_calls_per_turn (%d)", opt.maxPureCalls))
		}

		errs = append(errs, validateCalls(parsed.Calls, tools.AccessPure, opt.tools, false)...)
	case kindPlan:
		if parsed.Summary == "" {
			errs = append(errs, "plan summary is required")
		}

		if len(parsed.Calls) == 0 {
			errs = append(errs, "plan must contain at least one call")
		}

		if opt.maxPlanCalls > 0 && len(parsed.Calls) > opt.maxPlanCalls {
			errs = append(errs, fmt.Sprintf("plan exceeds max_calls_per_plan (%d)", opt.maxPlanCalls))
		}

		errs = append(errs, validateCalls(parsed.Calls, tools.AccessImpure, opt.tools, true)...)
		errs = append(errs, validateRepeats(parsed.Calls, opt.doneCalls)...)
	case kindDone:
		if parsed.Summary == "" {
			errs = append(errs, "done summary is required")
		}

		if len(parsed.Calls) > 0 {
			errs = append(errs, "done cannot include calls")
		}

		if len(parsed.Questions) > 0 {
			errs = append(errs, "done cannot include questions")
		}
	case kindQuestions:
		if parsed.Summary != "" {
			errs = append(errs, "questions cannot include a summary")
		}

		if len(parsed.Calls) > 0 {
			errs = append(errs, "questions cannot include calls")
		}

		if len(parsed.Questions) == 0 {
			errs = append(errs, "questions must contain at least one question")
		}

		if opt.maxQuestions > 0 && len(parsed.Questions) > opt.maxQuestions {
			errs = append(errs, fmt.Sprintf("questions exceeds max_questions_per_round (%d)", opt.maxQuestions))
		}

		errs = append(errs, validateQuestions(parsed.Questions)...)
	default:
		errs = append(errs, fmt.Sprintf("unknown kind %q", parsed.Kind))
	}

	if parsed.Kind != kindQuestions && len(parsed.Questions) > 0 {
		errs = append(errs, parsed.Kind+" cannot include questions")
	}

	return errs
}

func validateQuestions(questions []turnQuestion) []string {
	var errs []string

	seen := map[string]bool{}

	for i, question := range questions {
		if question.ID == "" {
			errs = append(errs, fmt.Sprintf("questions[%d]: id is required", i))
		} else if seen[question.ID] {
			errs = append(errs, fmt.Sprintf("questions[%d]: duplicate id %s", i, question.ID))
		} else {
			seen[question.ID] = true
		}

		if question.Prompt == "" {
			errs = append(errs, fmt.Sprintf("questions[%d]: prompt is required", i))
		}

		switch question.Kind {
		case "single_choice", "multi_choice":
			if len(question.Options) == 0 {
				errs = append(errs, fmt.Sprintf("questions[%d]: options are required", i))
			}
		case "date", "datetime", "confirm", "free_text":
		case "":
			errs = append(errs, fmt.Sprintf("questions[%d]: kind is required", i))
		default:
			errs = append(errs, fmt.Sprintf("questions[%d]: unknown kind %q", i, question.Kind))
		}

		optionIDs := map[string]bool{}
		for j, option := range question.Options {
			if option.ID == "" {
				errs = append(errs, fmt.Sprintf("questions[%d].options[%d]: id is required", i, j))
			} else if optionIDs[option.ID] {
				errs = append(errs, fmt.Sprintf("questions[%d].options[%d]: duplicate id %s", i, j, option.ID))
			} else {
				optionIDs[option.ID] = true
			}

			if option.Label == "" {
				errs = append(errs, fmt.Sprintf("questions[%d].options[%d]: label is required", i, j))
			}
		}
	}

	return errs
}

func validateCalls(calls []turnCall, want tools.Access, listed []tools.Tool, needSummary bool) []string {
	index := toolIndex(listed)

	var errs []string

	for i, call := range calls {
		tool, ok := index[call.Server+"/"+call.Tool]
		if !ok {
			errs = append(errs, fmt.Sprintf("calls[%d]: unknown tool %s/%s", i, call.Server, call.Tool))
			continue
		}

		if tool.Access != want {
			if want == tools.AccessPure {
				errs = append(errs, fmt.Sprintf("calls[%d]: %s/%s is impure", i, call.Server, call.Tool))
			} else {
				errs = append(errs, fmt.Sprintf("calls[%d]: %s/%s is pure", i, call.Server, call.Tool))
			}
		}

		if needSummary && call.Summary == "" {
			errs = append(errs, fmt.Sprintf("calls[%d]: summary is required", i))
		}

		if !needSummary && call.Summary != "" {
			errs = append(errs, fmt.Sprintf("calls[%d]: pure calls cannot include a summary", i))
		}

		if err := matchSchema(tool.InputSchema, call.Arguments); err != nil {
			errs = append(errs, fmt.Sprintf("calls[%d].arguments: %s", i, err.Error()))
		}
	}

	return errs
}

func validateRepeats(calls []turnCall, previous []agentcontract.Call) []string {
	var errs []string

	for i, call := range calls {
		for _, prev := range previous {
			if prev.Server != call.Server || prev.Tool != call.Tool || !sameJSON(prev.Arguments, call.Arguments) {
				continue
			}

			if prev.Status == "done" {
				errs = append(errs, fmt.Sprintf("calls[%d]: repeats a done call with the same tool and arguments", i))
			}
		}
	}

	return errs
}

func toolIndex(listed []tools.Tool) map[string]tools.Tool {
	out := make(map[string]tools.Tool, len(listed))
	for _, tool := range listed {
		out[tool.Server+"/"+tool.Name] = tool
	}

	return out
}

func matchSchema(schema, args json.RawMessage) error {
	if len(bytes.TrimSpace(args)) == 0 {
		return fmt.Errorf("arguments is empty")
	}

	var value any
	if err := json.Unmarshal(args, &value); err != nil {
		return fmt.Errorf("arguments is not valid JSON")
	}

	if _, ok := value.(map[string]any); !ok {
		return fmt.Errorf("arguments must be a JSON object")
	}

	if len(bytes.TrimSpace(schema)) == 0 || string(schema) == "null" || string(schema) == "{}" {
		return nil
	}

	compiler := jsonschema.NewCompiler()

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return nil
	}

	if err := compiler.AddResource("schema.json", doc); err != nil {
		return nil
	}

	compiled, err := compiler.Compile("schema.json")
	if err != nil {
		return nil
	}

	if err := compiled.Validate(value); err != nil {
		return fmt.Errorf("%s", err.Error())
	}

	return nil
}

func sameJSON(a, b json.RawMessage) bool {
	var left, right any
	if json.Unmarshal(a, &left) != nil || json.Unmarshal(b, &right) != nil {
		return bytes.Equal(bytes.TrimSpace(a), bytes.TrimSpace(b))
	}

	leftJSON, err1 := json.Marshal(left)

	rightJSON, err2 := json.Marshal(right)
	if err1 != nil || err2 != nil {
		return false
	}

	return bytes.Equal(leftJSON, rightJSON)
}
