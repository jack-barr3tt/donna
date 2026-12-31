package inference

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
)

// ChatRequest is one recorded Plan call.
type ChatRequest struct {
	Messages   []Message
	JSONSchema map[string]any
}

// ChatResponse is one queued Plan result.
type ChatResponse struct {
	Raw       string
	Reasoning string
	Usage     Usage
	Err       error
}

// FakeChat returns queued Plan responses and records requests.
type FakeChat struct {
	mu        sync.Mutex
	Responses []ChatResponse
	Requests  []ChatRequest
	ProbeErr  error
}

// Plan implements Chat.
func (f *FakeChat) Plan(_ context.Context, messages []Message, jsonSchema map[string]any) (string, string, Usage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Requests = append(f.Requests, ChatRequest{Messages: messages, JSONSchema: jsonSchema})
	if len(f.Responses) == 0 {
		return "", "", Usage{}, fmt.Errorf("fake chat: no queued response")
	}

	resp := f.Responses[0]
	f.Responses = f.Responses[1:]

	return resp.Raw, resp.Reasoning, resp.Usage, resp.Err
}

// Probe implements Chat.
func (f *FakeChat) Probe(context.Context) error {
	return f.ProbeErr
}

// FakeEmbedding returns deterministic hash-based vectors.
type FakeEmbedding struct {
	Dimensions int
	ProbeErr   error
	EmbedErr   error

	mu    sync.Mutex
	Calls []EmbedCall
}

// EmbedCall is one recorded Embed invocation.
type EmbedCall struct {
	Texts []string
	Kind  Kind
}

// Embed implements Embedder.
func (f *FakeEmbedding) Embed(_ context.Context, texts []string, kind Kind) ([][]float32, Usage, error) {
	f.mu.Lock()

	copied := append([]string(nil), texts...)
	f.Calls = append(f.Calls, EmbedCall{Texts: copied, Kind: kind})
	err := f.EmbedErr
	f.mu.Unlock()

	if err != nil {
		return nil, Usage{}, err
	}

	dims := f.Dimensions
	if dims <= 0 {
		dims = 768
	}

	out := make([][]float32, len(texts))
	for i, text := range texts {
		out[i] = hashVector(string(kind)+":"+text, dims)
	}

	return out, Usage{PromptTokens: len(texts), TotalTokens: len(texts)}, nil
}

// Probe implements Embedder.
func (f *FakeEmbedding) Probe(context.Context) error {
	return f.ProbeErr
}

func hashVector(text string, dims int) []float32 {
	out := make([]float32, dims)

	var seed [32]byte

	sum := sha256.Sum256([]byte(text))
	copy(seed[:], sum[:])

	for i := 0; i < dims; i++ {
		if i%8 == 0 && i > 0 {
			seed = sha256.Sum256(seed[:])
		}

		bits := binary.LittleEndian.Uint32(seed[(i%8)*4 : (i%8)*4+4])
		// Map to [-1, 1] so tests can compare without huge magnitudes.
		out[i] = float32(int32(bits)) / float32(math.MaxInt32)
	}

	return out
}
