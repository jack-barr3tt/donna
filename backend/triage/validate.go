package triage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/integrations"
)

var (
	actionIDPattern = regexp.MustCompile(`^a[1-9][0-9]*$`)
	refPattern      = regexp.MustCompile(`^@a[1-9][0-9]*$`)
)

// ValidatedAction is a plan action after core checks, with derived dependencies.
type ValidatedAction struct {
	Plan      PlanAction
	ID        uuid.UUID
	DependsOn []uuid.UUID
	Type      integrations.ActionType
}

// ValidatePlan checks a decoded plan against the registry, schema and §8.13 core rules.
func ValidatePlan(ctx context.Context, plan Plan, schema map[string]any, reg *integrations.Registry, limits config.Triage, vc integrations.ValidationContext) ([]ValidatedAction, []string) {
	var errs []string
	raw, err := json.Marshal(plan)
	if err != nil {
		return nil, []string{"plan could not be encoded"}
	}
	if err := validateJSON(schema, raw); err != nil {
		errs = append(errs, err.Error())
	}

	maxActions := limits.MaxActionsPerPlan
	if maxActions <= 0 {
		maxActions = 10
	}
	if len(plan.Actions) > maxActions {
		errs = append(errs, fmt.Sprintf("plan has %d actions; max is %d", len(plan.Actions), maxActions))
	}
	maxQuestions := limits.MaxQuestionsPerRound
	if maxQuestions <= 0 {
		maxQuestions = 4
	}
	if len(plan.Clarifications) > maxQuestions {
		errs = append(errs, fmt.Sprintf("plan has %d clarifications; max is %d", len(plan.Clarifications), maxQuestions))
	}
	if len(plan.Clarifications) > 0 {
		errs = append(errs, "clarifications are not handled yet; return a plan with an empty clarifications array")
	}

	ids := make(map[string]int, len(plan.Actions))
	assigned := make([]uuid.UUID, len(plan.Actions))
	for i, action := range plan.Actions {
		assigned[i] = uuid.New()
		if !actionIDPattern.MatchString(action.ID) {
			errs = append(errs, fmt.Sprintf("actions[%d].id %q must look like a1", i, action.ID))
			continue
		}
		if _, exists := ids[action.ID]; exists {
			errs = append(errs, fmt.Sprintf("duplicate action id %s", action.ID))
			continue
		}
		ids[action.ID] = i
	}

	out := make([]ValidatedAction, 0, len(plan.Actions))
	graph := make([][]int, len(plan.Actions))
	for i, action := range plan.Actions {
		at, ok := reg.Action(action.Type)
		if !ok {
			errs = append(errs, fmt.Sprintf("actions[%d].type %q is not enabled", i, action.Type))
			continue
		}
		if err := validateJSONBytes(at.Params, action.Params); err != nil {
			errs = append(errs, fmt.Sprintf("actions[%d].params: %s", i, err.Error()))
		}
		refs, refErrs := collectRefs(action.Params)
		for _, msg := range refErrs {
			errs = append(errs, fmt.Sprintf("actions[%d]: %s", i, msg))
		}
		var deps []uuid.UUID
		for _, ref := range refs {
			j, ok := ids[ref]
			if !ok {
				errs = append(errs, fmt.Sprintf("actions[%d] references unknown action %s", i, ref))
				continue
			}
			if j >= i {
				errs = append(errs, fmt.Sprintf("actions[%d] references %s which is not an earlier action", i, ref))
				continue
			}
			graph[i] = append(graph[i], j)
			deps = append(deps, assigned[j])
		}
		if at.Validate != nil {
			if err := at.Validate(ctx, action.Params, vc); err != nil {
				errs = append(errs, fmt.Sprintf("actions[%d] %s: %s", i, action.Type, err.Error()))
			}
		}
		out = append(out, ValidatedAction{
			Plan:      action,
			ID:        assigned[i],
			DependsOn: uniqueUUIDs(deps),
			Type:      at,
		})
	}
	if cycle := findCycle(graph); cycle != "" {
		errs = append(errs, "action references contain a cycle: "+cycle)
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return out, nil
}

func collectRefs(raw json.RawMessage) ([]string, []string) {
	var v any
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, []string{"params are not valid JSON"}
	}
	var refs []string
	var errs []string
	walkRefs(v, &refs, &errs)
	return refs, errs
}

func walkRefs(v any, refs *[]string, errs *[]string) {
	switch val := v.(type) {
	case string:
		if strings.HasPrefix(val, "@") {
			if !refPattern.MatchString(val) {
				*errs = append(*errs, fmt.Sprintf("invalid reference %q", val))
				return
			}
			*refs = append(*refs, strings.TrimPrefix(val, "@"))
		}
	case []any:
		for _, item := range val {
			walkRefs(item, refs, errs)
		}
	case map[string]any:
		for _, item := range val {
			walkRefs(item, refs, errs)
		}
	}
}

func findCycle(graph [][]int) string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make([]int, len(graph))
	var stack []int
	var cycle string
	var visit func(int) bool
	visit = func(n int) bool {
		color[n] = gray
		stack = append(stack, n)
		for _, next := range graph[n] {
			if color[next] == gray {
				cycle = formatCycle(stack, next)
				return true
			}
			if color[next] == white && visit(next) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return false
	}
	for i := range graph {
		if color[i] == white && visit(i) {
			return cycle
		}
	}
	return ""
}

func formatCycle(stack []int, start int) string {
	parts := make([]string, 0, len(stack)+1)
	seen := false
	for _, n := range stack {
		if n == start {
			seen = true
		}
		if seen {
			parts = append(parts, fmt.Sprintf("a%d", n+1))
		}
	}
	parts = append(parts, fmt.Sprintf("a%d", start+1))
	return strings.Join(parts, " -> ")
}

func uniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return []uuid.UUID{}
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func validateJSON(schema map[string]any, raw []byte) error {
	return validateCompiled(schema, raw)
}

func validateJSONBytes(schema json.RawMessage, raw json.RawMessage) error {
	obj, err := schemaObject(schema)
	if err != nil {
		return err
	}
	obj, err = jsonValue(obj)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	return validateCompiled(obj, raw)
}

func validateCompiled(schema map[string]any, raw []byte) error {
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("schema.json", schema); err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	compiled, err := compiler.Compile("schema.json")
	if err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("json: %w", err)
	}
	if err := compiled.Validate(inst); err != nil {
		return err
	}
	return nil
}

// DecodePlan parses model output into a Plan.
func DecodePlan(raw string) (Plan, error) {
	var plan Plan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return Plan{}, fmt.Errorf("plan json: %w", err)
	}
	if plan.Actions == nil {
		plan.Actions = []PlanAction{}
	}
	if plan.Clarifications == nil {
		plan.Clarifications = []Clarification{}
	}
	return plan, nil
}
