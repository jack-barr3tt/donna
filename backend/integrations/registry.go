// Package integrations holds the integration interfaces, registry and credential store (spec §8.4).
package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"gopkg.in/yaml.v3"

	"github.com/jack-barr3tt/donna/backend/index"
)

// Trust is the trust level of a capture source, context block or lookup result.
type Trust string

const (
	TrustTrusted   Trust = "trusted"
	TrustUntrusted Trust = "untrusted"
)

// ApprovalMode is the default approval for an action type.
type ApprovalMode string

const (
	ApprovalAuto     ApprovalMode = "auto"
	ApprovalManual   ApprovalMode = "manual"
	ApprovalBlocking ApprovalMode = "blocking"
)

// Params is a JSON object of action or lookup parameters.
type Params = json.RawMessage

// ExternalRef identifies a record created or changed by an action.
type ExternalRef = json.RawMessage

// Undo is the data needed to reverse an action.
type Undo = json.RawMessage

// Display is how the app shows an action, lookup or context block.
type Display struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Link     string `json:"link,omitempty"`
	Icon     string `json:"icon,omitempty"`
}

// ContextBlock is one bounded piece of context added to a triage run.
type ContextBlock struct {
	Name        string
	Text        string
	Trust       Trust
	TokenBudget int
}

// ContextRequest is the capture a context provider is asked about.
type ContextRequest struct {
	CaptureID  string
	Body       string
	CapturedAt time.Time
	Timezone   string
	Metadata   map[string]any
}

// LookupResult is the bounded output of a lookup.
type LookupResult struct {
	Text    string
	Trust   Trust
	Display Display
}

// ValidationContext is the core information an action type may use in Validate.
type ValidationContext struct {
	CaptureID string
	Timezone  string
}

// SourceSpec is one inbound capture source.
type SourceSpec struct {
	Name  string
	Trust Trust
}

// PanelType is one dashboard panel.
type PanelType struct {
	Name  string
	Title string
}

// Integration is registered at startup.
type Integration interface {
	Name() string
	Health(ctx context.Context) error
}

// CaptureSource creates captures.
type CaptureSource interface {
	Sources() []SourceSpec
}

// ContextProvider adds context to every triage run.
type ContextProvider interface {
	Context(ctx context.Context, req ContextRequest) ([]ContextBlock, error)
}

// LookupProvider offers read-only queries the model may request.
type LookupProvider interface {
	Lookups() []LookupType
}

// LookupType is one lookup the model may request.
type LookupType struct {
	Name        string
	Description string
	Params      json.RawMessage
	Example     json.RawMessage
	Trust       Trust
	TokenBudget int
	Run         func(ctx context.Context, p Params) (LookupResult, error)
}

// ActionProvider offers action types the model may plan.
type ActionProvider interface {
	Actions() []ActionType
}

// ActionType is one action the model may plan.
type ActionType struct {
	Name            string
	Description     string
	Params          json.RawMessage
	Example         json.RawMessage
	DefaultApproval ApprovalMode
	Validate        func(ctx context.Context, p Params, vc ValidationContext) error
	Execute         func(ctx context.Context, p Params) (ExternalRef, Undo, error)
	Undo            func(ctx context.Context, ref ExternalRef, u Undo) error
	Refresh         func(ctx context.Context, ref ExternalRef) (json.RawMessage, error)
	Display         func(p Params, ref *ExternalRef) Display
}

// Indexer feeds the shared document index.
type Indexer interface {
	Index(ctx context.Context, w index.Writer) error
}

// Fake builds an in-memory integration for evals.
type Fake interface {
	Fake(fixture yaml.Node) (Integration, error)
}

// PanelProvider offers dashboard panels.
type PanelProvider interface {
	Panels() []PanelType
}

// TypeDoc is prompt documentation for a lookup or action type.
type TypeDoc struct {
	Name        string
	Description string
	Example     json.RawMessage
}

// Status is one integration as reported by GET /integrations.
type Status struct {
	Name    string
	Enabled bool
	Healthy bool
	Error   string
}

type registered struct {
	integration Integration
	enabled     bool
	core        bool
}

// Registry holds enabled integrations and the lookup and action types they contribute.
type Registry struct {
	items   []registered
	lookups map[string]ownedLookup
	actions map[string]ownedAction
}

type ownedLookup struct {
	owner string
	typ   LookupType
}

type ownedAction struct {
	owner string
	typ   ActionType
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		lookups: make(map[string]ownedLookup),
		actions: make(map[string]ownedAction),
	}
}

// Enabled reports whether a raw integration section is enabled.
// A missing section or a missing enabled key is treated as disabled.
func Enabled(section map[string]any) bool {
	if section == nil {
		return false
	}
	v, ok := section["enabled"]
	if !ok {
		return false
	}
	b, ok := v.(bool)
	return ok && b
}

// Decode maps a raw integration section into dest. Unknown keys fail.
func Decode(section map[string]any, dest any) error {
	if section == nil {
		section = map[string]any{}
	}
	dec, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:     "mapstructure",
		Result:      dest,
		ErrorUnused: true,
	})
	if err != nil {
		return fmt.Errorf("decoder: %w", err)
	}
	if err := dec.Decode(section); err != nil {
		return fmt.Errorf("decode integration config: %w", err)
	}
	return nil
}

// Register adds an enabled integration. Disabled integrations should use RegisterDisabled.
func (r *Registry) Register(in Integration) error {
	return r.register(in, false)
}

// RegisterCore adds core lookup and action types. Core is omitted from Status.
func (r *Registry) RegisterCore(in Integration) error {
	return r.register(in, true)
}

// RegisterDisabled records an integration that is configured but not enabled.
func (r *Registry) RegisterDisabled(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("integration name is required")
	}
	if r.byName(name) != nil {
		return fmt.Errorf("integration %s is already registered", name)
	}
	r.items = append(r.items, registered{integration: named{name: name}, enabled: false})
	return nil
}

func (r *Registry) register(in Integration, core bool) error {
	if in == nil {
		return fmt.Errorf("integration is required")
	}
	name := strings.TrimSpace(in.Name())
	if name == "" {
		return fmt.Errorf("integration name is required")
	}
	if r.byName(name) != nil {
		return fmt.Errorf("integration %s is already registered", name)
	}

	var lookups []LookupType
	if lp, ok := in.(LookupProvider); ok {
		lookups = lp.Lookups()
	}
	var actions []ActionType
	if ap, ok := in.(ActionProvider); ok {
		actions = ap.Actions()
	}
	pendingLookups := make(map[string]ownedLookup)
	pendingActions := make(map[string]ownedAction)
	for _, lt := range lookups {
		if err := r.checkLookup(name, lt, pendingLookups, pendingActions); err != nil {
			return err
		}
		lt.Name = strings.TrimSpace(lt.Name)
		pendingLookups[lt.Name] = ownedLookup{owner: name, typ: lt}
	}
	for _, at := range actions {
		if err := r.checkAction(name, at, pendingLookups, pendingActions); err != nil {
			return err
		}
		at.Name = strings.TrimSpace(at.Name)
		pendingActions[at.Name] = ownedAction{owner: name, typ: at}
	}
	for n, item := range pendingLookups {
		r.lookups[n] = item
	}
	for n, item := range pendingActions {
		r.actions[n] = item
	}

	r.items = append(r.items, registered{integration: in, enabled: true, core: core})
	return nil
}

func (r *Registry) checkLookup(owner string, lt LookupType, pendingLookups map[string]ownedLookup, pendingActions map[string]ownedAction) error {
	name := strings.TrimSpace(lt.Name)
	if name == "" {
		return fmt.Errorf("integration %s registered a lookup with an empty name", owner)
	}
	if prev, ok := r.lookups[name]; ok {
		return fmt.Errorf("lookup %s is registered by both %s and %s", name, prev.owner, owner)
	}
	if prev, ok := pendingLookups[name]; ok {
		return fmt.Errorf("lookup %s is registered by both %s and %s", name, prev.owner, owner)
	}
	if prev, ok := r.actions[name]; ok {
		return fmt.Errorf("name %s is registered as an action by %s and as a lookup by %s", name, prev.owner, owner)
	}
	if prev, ok := pendingActions[name]; ok {
		return fmt.Errorf("name %s is registered as an action by %s and as a lookup by %s", name, prev.owner, owner)
	}
	return nil
}

func (r *Registry) checkAction(owner string, at ActionType, pendingLookups map[string]ownedLookup, pendingActions map[string]ownedAction) error {
	name := strings.TrimSpace(at.Name)
	if name == "" {
		return fmt.Errorf("integration %s registered an action with an empty name", owner)
	}
	if prev, ok := r.actions[name]; ok {
		return fmt.Errorf("action %s is registered by both %s and %s", name, prev.owner, owner)
	}
	if prev, ok := pendingActions[name]; ok {
		return fmt.Errorf("action %s is registered by both %s and %s", name, prev.owner, owner)
	}
	if prev, ok := r.lookups[name]; ok {
		return fmt.Errorf("name %s is registered as a lookup by %s and as an action by %s", name, prev.owner, owner)
	}
	if prev, ok := pendingLookups[name]; ok {
		return fmt.Errorf("name %s is registered as a lookup by %s and as an action by %s", name, prev.owner, owner)
	}
	return nil
}

func (r *Registry) byName(name string) *registered {
	for i := range r.items {
		if r.items[i].integration.Name() == name {
			return &r.items[i]
		}
	}
	return nil
}

// Lookups returns enabled lookup types.
func (r *Registry) Lookups() []LookupType {
	out := make([]LookupType, 0, len(r.lookups))
	for _, item := range r.lookups {
		out = append(out, item.typ)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Actions returns enabled action types.
func (r *Registry) Actions() []ActionType {
	out := make([]ActionType, 0, len(r.actions))
	for _, item := range r.actions {
		out = append(out, item.typ)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Lookup returns an enabled lookup type.
func (r *Registry) Lookup(name string) (LookupType, bool) {
	item, ok := r.lookups[name]
	return item.typ, ok
}

// Action returns an enabled action type.
func (r *Registry) Action(name string) (ActionType, bool) {
	item, ok := r.actions[name]
	return item.typ, ok
}

// LookupSchema returns the JSON Schema fragment for an enabled lookup.
func (r *Registry) LookupSchema(name string) (json.RawMessage, bool) {
	item, ok := r.lookups[name]
	if !ok {
		return nil, false
	}
	return item.typ.Params, true
}

// ActionSchema returns the JSON Schema fragment for an enabled action.
func (r *Registry) ActionSchema(name string) (json.RawMessage, bool) {
	item, ok := r.actions[name]
	if !ok {
		return nil, false
	}
	return item.typ.Params, true
}

// LookupDocs returns prompt documentation for enabled lookups.
func (r *Registry) LookupDocs() []TypeDoc {
	out := make([]TypeDoc, 0, len(r.lookups))
	for _, item := range r.lookups {
		out = append(out, TypeDoc{Name: item.typ.Name, Description: item.typ.Description, Example: item.typ.Example})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ActionDocs returns prompt documentation for enabled actions.
func (r *Registry) ActionDocs() []TypeDoc {
	out := make([]TypeDoc, 0, len(r.actions))
	for _, item := range r.actions {
		out = append(out, TypeDoc{Name: item.typ.Name, Description: item.typ.Description, Example: item.typ.Example})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// DefaultApproval returns the integration default for an enabled action type.
func (r *Registry) DefaultApproval(name string) (ApprovalMode, bool) {
	item, ok := r.actions[name]
	if !ok {
		return "", false
	}
	return item.typ.DefaultApproval, true
}

// ContextProviders returns enabled integrations that add triage context.
func (r *Registry) ContextProviders() []ContextProvider {
	var out []ContextProvider
	for _, item := range r.items {
		if !item.enabled {
			continue
		}
		if cp, ok := item.integration.(ContextProvider); ok {
			out = append(out, cp)
		}
	}
	return out
}

// Integrations returns enabled integrations, excluding core.
func (r *Registry) Integrations() []Integration {
	var out []Integration
	for _, item := range r.items {
		if item.enabled && !item.core {
			out = append(out, item.integration)
		}
	}
	return out
}

// Status reports every registered integration and its health.
func (r *Registry) Status(ctx context.Context) []Status {
	var out []Status
	for _, item := range r.items {
		if item.core {
			continue
		}
		st := Status{Name: item.integration.Name(), Enabled: item.enabled, Healthy: true}
		if item.enabled {
			if err := item.integration.Health(ctx); err != nil {
				st.Healthy = false
				st.Error = err.Error()
			}
		}
		out = append(out, st)
	}
	return out
}

type named struct{ name string }

func (n named) Name() string { return n.name }

func (n named) Health(context.Context) error { return nil }
