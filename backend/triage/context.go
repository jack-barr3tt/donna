package triage

import (
	"context"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/integrations"
)

const defaultContextTimeout = 15 * time.Second

// AssembleContext gathers the capture and every enabled context provider.
// Providers run concurrently. A failing or timed-out provider adds an error
// block rather than failing the run. Each block is truncated to its token budget
// (about four characters per token).
func AssembleContext(ctx context.Context, cap captures.Capture, reg *integrations.Registry, timeout time.Duration) ContextSnapshot {
	if timeout <= 0 {
		timeout = defaultContextTimeout
	}
	snap := ContextSnapshot{
		Capture: CaptureContext{
			ID:         cap.ID.String(),
			Source:     cap.Source,
			Body:       cap.Body,
			CapturedAt: cap.CapturedAt.UTC().Format(time.RFC3339),
			CapturedTZ: cap.CapturedTZ,
			Metadata:   cap.Metadata,
			Trust:      cap.Trust,
		},
	}
	if snap.Capture.Metadata == nil {
		snap.Capture.Metadata = map[string]any{}
	}
	if reg == nil {
		return snap
	}
	providers := reg.ContextProviders()
	if len(providers) == 0 {
		return snap
	}

	req := integrations.ContextRequest{
		CaptureID:  cap.ID.String(),
		Body:       cap.Body,
		CapturedAt: cap.CapturedAt,
		Timezone:   cap.CapturedTZ,
		Metadata:   cap.Metadata,
	}
	type result struct {
		blocks []integrations.ContextBlock
		err    error
		name   string
	}
	out := make([]result, len(providers))
	var wg sync.WaitGroup
	for i, provider := range providers {
		wg.Add(1)
		go func(i int, provider integrations.ContextProvider) {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			name := providerName(provider)
			blocks, err := provider.Context(pctx, req)
			out[i] = result{blocks: blocks, err: err, name: name}
		}(i, provider)
	}
	wg.Wait()

	for _, item := range out {
		if item.err != nil {
			snap.Blocks = append(snap.Blocks, Block{
				Name:  item.name,
				Text:  fmt.Sprintf("context unavailable: %s", item.err.Error()),
				Trust: string(integrations.TrustUntrusted),
			})
			continue
		}
		for _, block := range item.blocks {
			name := block.Name
			if name == "" {
				name = item.name
			}
			trust := string(block.Trust)
			if trust == "" {
				trust = string(integrations.TrustTrusted)
			}
			snap.Blocks = append(snap.Blocks, Block{
				Name:  name,
				Text:  truncateTokens(block.Text, block.TokenBudget),
				Trust: trust,
			})
		}
	}
	return snap
}

func providerName(provider integrations.ContextProvider) string {
	if in, ok := provider.(integrations.Integration); ok {
		return in.Name()
	}
	return "context"
}

func truncateTokens(text string, budget int) string {
	if budget <= 0 {
		return text
	}
	maxChars := budget * 4
	if utf8.RuneCountInString(text) <= maxChars {
		return text
	}
	runes := []rune(text)
	if maxChars < 1 {
		return ""
	}
	return string(runes[:maxChars])
}
