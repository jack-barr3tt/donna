package inference

import (
	"context"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	// PurposeUnknown is stored when a call has no purpose on the context.
	PurposeUnknown = "unknown"
	// PurposeAgentTurn is one agent planning call.
	PurposeAgentTurn = "agent_turn"
	// PurposeAgentRepair is a second agent call after a validation failure.
	PurposeAgentRepair = "agent_repair"
	// PurposeThreadSummaryInitial is the first sidebar summary.
	PurposeThreadSummaryInitial = "thread_summary_initial"
	// PurposeThreadSummaryRefined is a later sidebar summary.
	PurposeThreadSummaryRefined = "thread_summary_refined"
	// PurposeMemoryDocumentEmbed embeds one stored memory.
	PurposeMemoryDocumentEmbed = "memory_document_embed"
	// PurposeMemoryReembed embeds a batch of memories after a model change.
	PurposeMemoryReembed = "memory_reembed"
	// PurposeMemoryQueryEmbed embeds a search or close-match query.
	PurposeMemoryQueryEmbed = "memory_query_embed"
	// PurposeMemoryHintEmbed embeds a query used to hint relevant memories.
	PurposeMemoryHintEmbed = "memory_hint_embed"
	// PurposeVisionProbe is the settings check that sends a tiny image.
	PurposeVisionProbe = "vision_probe"

	kindChat      = "chat"
	kindEmbedding = "embedding"
	maxErrorRunes = 500
)

type callKey struct{}

// CallMeta is the purpose and optional thread or memory for one inference call.
type CallMeta struct {
	Purpose  string
	ThreadID uuid.UUID
	MemoryID uuid.UUID
}

// Recorder stores one completed chat or embedding call.
type Recorder interface {
	Record(ctx context.Context, call RecordedCall)
}

// RecordedCall is one inference request after it returns.
type RecordedCall struct {
	Kind     string
	Purpose  string
	Model    string
	Usage    Usage
	ThreadID uuid.UUID
	MemoryID uuid.UUID
	Latency  time.Duration
	Err      error
}

// WithCall attaches purpose and optional thread or memory IDs to ctx.
func WithCall(ctx context.Context, purpose string, threadID, memoryID uuid.UUID) context.Context {
	return context.WithValue(ctx, callKey{}, CallMeta{
		Purpose:  purpose,
		ThreadID: threadID,
		MemoryID: memoryID,
	})
}

// CallFrom returns the purpose metadata on ctx, or unknown.
func CallFrom(ctx context.Context) CallMeta {
	got, _ := ctx.Value(callKey{}).(CallMeta)
	if got.Purpose == "" {
		got.Purpose = PurposeUnknown
	}

	return got
}

// StoreRecorder writes inference calls to Postgres. Insert failures are logged.
type StoreRecorder struct {
	db *store.Store
}

// NewStoreRecorder returns a recorder over db.
func NewStoreRecorder(db *store.Store) StoreRecorder {
	return StoreRecorder{db: db}
}

// Record implements Recorder.
func (r StoreRecorder) Record(ctx context.Context, call RecordedCall) {
	if r.db == nil {
		return
	}

	in := store.InferenceCallInsert{
		Kind:             call.Kind,
		Purpose:          call.Purpose,
		Model:            call.Model,
		PromptTokens:     call.Usage.PromptTokens,
		CompletionTokens: call.Usage.CompletionTokens,
		TotalTokens:      call.Usage.TotalTokens,
		CachedTokens:     call.Usage.CachedTokens,
		ReasoningTokens:  call.Usage.ReasoningTokens,
		LatencyMS:        int(call.Latency / time.Millisecond),
		OK:               call.Err == nil,
		Error:            clipError(call.Err),
	}
	if call.ThreadID != uuid.Nil {
		id := call.ThreadID
		in.ThreadID = &id
	}

	if call.MemoryID != uuid.Nil {
		id := call.MemoryID
		in.MemoryID = &id
	}

	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()

	if err := r.db.InsertInferenceCall(writeCtx, in); err != nil {
		slog.Error("record inference usage", "err", err)
	}
}

type recordingChat struct {
	inner Chat
	rec   Recorder
	model string
}

func wrapChat(inner Chat, rec Recorder, model string) Chat {
	if inner == nil || rec == nil {
		return inner
	}

	return recordingChat{inner: inner, rec: rec, model: model}
}

func (c recordingChat) Plan(ctx context.Context, messages []Message, jsonSchema map[string]any) (string, string, Usage, error) {
	start := time.Now()
	raw, reasoning, usage, err := c.inner.Plan(ctx, messages, jsonSchema)
	recordCall(ctx, c.rec, RecordedCall{
		Kind:    kindChat,
		Model:   c.model,
		Usage:   usage,
		Latency: time.Since(start),
		Err:     err,
	})

	return raw, reasoning, usage, err
}

func (c recordingChat) Probe(ctx context.Context) error {
	return c.inner.Probe(ctx)
}

type recordingEmbedder struct {
	inner Embedder
	rec   Recorder
	model string
}

func wrapEmbedder(inner Embedder, rec Recorder, model string) Embedder {
	if inner == nil || rec == nil {
		return inner
	}

	return recordingEmbedder{inner: inner, rec: rec, model: model}
}

func (e recordingEmbedder) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, Usage, error) {
	start := time.Now()
	vecs, usage, err := e.inner.Embed(ctx, texts, kind)
	recordCall(ctx, e.rec, RecordedCall{
		Kind:    kindEmbedding,
		Model:   e.model,
		Usage:   usage,
		Latency: time.Since(start),
		Err:     err,
	})

	return vecs, usage, err
}

func (e recordingEmbedder) Probe(ctx context.Context) error {
	return e.inner.Probe(ctx)
}

func recordCall(ctx context.Context, rec Recorder, call RecordedCall) {
	if rec == nil {
		return
	}

	meta := CallFrom(ctx)
	call.Purpose = meta.Purpose
	call.ThreadID = meta.ThreadID
	call.MemoryID = meta.MemoryID
	rec.Record(ctx, call)
}

func clipError(err error) string {
	if err == nil {
		return ""
	}

	msg := err.Error()
	if utf8.RuneCountInString(msg) <= maxErrorRunes {
		return msg
	}

	runes := []rune(msg)

	return string(runes[:maxErrorRunes])
}
