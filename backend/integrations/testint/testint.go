// Package testint is a toy integration that exercises every registry role.
//
// It pretends to manage a pond of rubber ducks: lookup ducks.search finds ducks
// by name, and action duck.add puts another duck in the pond. The example is
// concrete enough to picture and silly enough that Donna will never ship a real
// duck-pond integration. Core tests import this package; production main.go does not.
package testint

import (
	"context"
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/jack-barr3tt/donna/backend/index"
	"github.com/jack-barr3tt/donna/backend/integrations"
)

const (
	// Name is the integration name.
	Name = "testint"
	// LookupName is the toy lookup type.
	LookupName = "ducks.search"
	// ActionName is the toy action type.
	ActionName = "duck.add"
)

// Config is the raw section decoded from integrations.testint.
type Config struct {
	Enabled bool   `mapstructure:"enabled"`
	Label   string `mapstructure:"label"`
}

// Integration is the toy duck-pond integration.
type Integration struct {
	name   string
	label  string
	ducks  []string
	health error
}

// Open decodes section and returns the integration. Disabled sections return enabled=false.
func Open(section map[string]any) (*Integration, bool, error) {
	var cfg Config
	if err := integrations.Decode(section, &cfg); err != nil {
		return nil, false, err
	}
	if !cfg.Enabled {
		return nil, false, nil
	}
	label := cfg.Label
	if label == "" {
		label = "Duck pond"
	}
	return &Integration{name: Name, label: label, ducks: []string{"captain", "admiral"}}, true, nil
}

// Named returns an enabled toy integration registered under name.
func Named(name string) *Integration {
	return &Integration{name: name, label: "Duck pond", ducks: []string{"captain", "admiral"}}
}

// SetHealth makes Health return err.
func (in *Integration) SetHealth(err error) { in.health = err }

// Name implements integrations.Integration.
func (in *Integration) Name() string {
	if in.name == "" {
		return Name
	}
	return in.name
}

// Health implements integrations.Integration.
func (in *Integration) Health(context.Context) error { return in.health }

// Sources implements integrations.CaptureSource.
func (in *Integration) Sources() []integrations.SourceSpec {
	return []integrations.SourceSpec{{Name: "testint", Trust: integrations.TrustTrusted}}
}

// Context implements integrations.ContextProvider.
func (in *Integration) Context(_ context.Context, req integrations.ContextRequest) ([]integrations.ContextBlock, error) {
	return []integrations.ContextBlock{{
		Name:        "testint",
		Text:        fmt.Sprintf("%s for %s: %s", in.label, req.CaptureID, req.Body),
		Trust:       integrations.TrustTrusted,
		TokenBudget: 200,
	}}, nil
}

// Lookups implements integrations.LookupProvider.
func (in *Integration) Lookups() []integrations.LookupType {
	return []integrations.LookupType{{
		Name:        LookupName,
		Description: "Search the duck pond by name.",
		Params:      json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`),
		Example:     json.RawMessage(`{"query":"captain"}`),
		Trust:       integrations.TrustTrusted,
		TokenBudget: 200,
		Run:         in.runSearch,
	}}
}

func (in *Integration) runSearch(_ context.Context, p integrations.Params) (integrations.LookupResult, error) {
	var got struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(p, &got); err != nil {
		return integrations.LookupResult{}, fmt.Errorf("ducks.search params: %w", err)
	}
	return integrations.LookupResult{
		Text:    fmt.Sprintf("ducks matching %q: %v", got.Query, in.ducks),
		Trust:   integrations.TrustTrusted,
		Display: integrations.Display{Title: "Duck search", Subtitle: got.Query},
	}, nil
}

// Actions implements integrations.ActionProvider.
func (in *Integration) Actions() []integrations.ActionType {
	return []integrations.ActionType{{
		Name:            ActionName,
		Description:     "Add a rubber duck to the pond.",
		Params:          json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`),
		Example:         json.RawMessage(`{"name":"pip"}`),
		DefaultApproval: integrations.ApprovalManual,
		Validate:        validateAdd,
		Execute:         in.executeAdd,
		Undo:            in.undoAdd,
		Refresh:         in.refresh,
		Display:         displayAdd,
	}}
}

func validateAdd(_ context.Context, p integrations.Params, _ integrations.ValidationContext) error {
	var got struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(p, &got); err != nil {
		return fmt.Errorf("duck.add params: %w", err)
	}
	if got.Name == "" {
		return fmt.Errorf("duck.add.name is required")
	}
	return nil
}

func (in *Integration) executeAdd(_ context.Context, p integrations.Params) (integrations.ExternalRef, integrations.Undo, error) {
	var got struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(p, &got); err != nil {
		return nil, nil, fmt.Errorf("duck.add params: %w", err)
	}
	in.ducks = append(in.ducks, got.Name)
	ref, err := json.Marshal(map[string]string{"duck": got.Name})
	if err != nil {
		return nil, nil, err
	}
	return ref, json.RawMessage(`{}`), nil
}

func (in *Integration) undoAdd(_ context.Context, ref integrations.ExternalRef, _ integrations.Undo) error {
	var got struct {
		Duck string `json:"duck"`
	}
	if err := json.Unmarshal(ref, &got); err != nil {
		return fmt.Errorf("duck.add ref: %w", err)
	}
	kept := in.ducks[:0]
	for _, d := range in.ducks {
		if d != got.Duck {
			kept = append(kept, d)
		}
	}
	in.ducks = kept
	return nil
}

func (in *Integration) refresh(_ context.Context, ref integrations.ExternalRef) (json.RawMessage, error) {
	return ref, nil
}

func displayAdd(p integrations.Params, _ *integrations.ExternalRef) integrations.Display {
	var got struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(p, &got)
	return integrations.Display{Title: got.Name, Icon: "drop"}
}

// Index implements integrations.Indexer.
func (in *Integration) Index(ctx context.Context, w index.Writer) error {
	for _, name := range in.ducks {
		if err := w.Put(ctx, index.Document{
			ID:      name,
			Title:   name,
			Content: name,
			Trust:   index.TrustTrusted,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Fake implements integrations.Fake.
func (in *Integration) Fake(fixture yaml.Node) (integrations.Integration, error) {
	var body struct {
		Ducks []string `yaml:"ducks"`
		Label string   `yaml:"label"`
	}
	if fixture.Kind != 0 {
		if err := fixture.Decode(&body); err != nil {
			return nil, fmt.Errorf("testint fixture: %w", err)
		}
	}
	label := body.Label
	if label == "" {
		label = in.label
	}
	ducks := body.Ducks
	if ducks == nil {
		ducks = append([]string(nil), in.ducks...)
	}
	return &Integration{name: in.Name(), label: label, ducks: ducks}, nil
}

// Panels implements integrations.PanelProvider.
func (in *Integration) Panels() []integrations.PanelType {
	return []integrations.PanelType{{Name: "testint.ducks", Title: in.label}}
}

var (
	_ integrations.Integration     = (*Integration)(nil)
	_ integrations.CaptureSource   = (*Integration)(nil)
	_ integrations.ContextProvider = (*Integration)(nil)
	_ integrations.LookupProvider  = (*Integration)(nil)
	_ integrations.ActionProvider  = (*Integration)(nil)
	_ integrations.Indexer         = (*Integration)(nil)
	_ integrations.Fake            = (*Integration)(nil)
	_ integrations.PanelProvider   = (*Integration)(nil)
)
