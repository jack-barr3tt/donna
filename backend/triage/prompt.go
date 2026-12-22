package triage

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jack-barr3tt/donna/backend/integrations"
	"github.com/jack-barr3tt/donna/backend/triage/prompts"
)

func formatDocs(docs []integrations.TypeDoc) string {
	if len(docs) == 0 {
		return "(none enabled)"
	}
	var b strings.Builder
	for i, doc := range docs {
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "%s: %s", doc.Name, doc.Description)
		if len(doc.Example) > 0 {
			fmt.Fprintf(&b, "\nExample: %s", compactJSON(doc.Example))
		}
	}
	return b.String()
}

func compactJSON(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(raw)
	}
	return string(b)
}

func renderTriagePrompt(reg *integrations.Registry, schema map[string]any) (text, version string, err error) {
	schemaText, err := SchemaJSON(schema)
	if err != nil {
		return "", "", err
	}
	return prompts.Render("triage", prompts.TriageData{
		Schema:  schemaText,
		Lookups: formatDocs(reg.LookupDocs()),
		Actions: formatDocs(reg.ActionDocs()),
	})
}

func renderRepairPrompt(errors []string, plan string) (text, version string, err error) {
	return prompts.Render("repair", prompts.RepairData{
		Errors: strings.Join(errors, "\n"),
		Plan:   plan,
	})
}

func userContextMessage(snap ContextSnapshot) string {
	var b strings.Builder
	b.WriteString("Capture:\n")
	b.WriteString(snap.Capture.Body)
	b.WriteString("\n\nTrust: ")
	b.WriteString(snap.Capture.Trust)
	if snap.Capture.Source != "" {
		b.WriteString("\nSource: ")
		b.WriteString(snap.Capture.Source)
	}
	if len(snap.Capture.Metadata) > 0 {
		meta, err := json.Marshal(snap.Capture.Metadata)
		if err == nil {
			b.WriteString("\nMetadata: ")
			b.Write(meta)
		}
	}
	for _, block := range snap.Blocks {
		b.WriteString("\n\n[")
		b.WriteString(block.Trust)
		b.WriteString("] ")
		b.WriteString(block.Name)
		b.WriteString(":\n")
		b.WriteString(block.Text)
	}
	return b.String()
}
