// Package sync implements the offline-first push/pull protocol (spec §6).
package sync

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/store"
)

// Result statuses and rejection reasons (spec §6.1).
const (
	StatusApplied   = "applied"
	StatusDuplicate = "duplicate"
	StatusRejected  = "rejected"

	ReasonUnknownReference = "unknown_reference"
	ReasonInvalidState     = "invalid_state"
	ReasonValidation       = "validation"
)

// VisibleSeqSQL is the pull predicate that keeps a client from skipping a seq
// assigned by a transaction that has not committed yet. See ticket 005 Notes.
const VisibleSeqSQL = store.VisibleSeqSQL

// Op is one client operation in a push batch.
type Op struct {
	OpID       uuid.UUID
	Type       string
	ClientTime string
	Payload    json.RawMessage
}

// Result is the outcome of applying one op. Duplicate responses carry the
// original stored result in Original.
type Result struct {
	Status   string  `json:"status"`
	Reason   string  `json:"reason,omitempty"`
	Original *Result `json:"result,omitempty"`
}

// Applied is a successful op result.
func Applied() Result { return Result{Status: StatusApplied} }

// Rejected is a business rejection that is stored and never retried.
func Rejected(reason string) Result {
	return Result{Status: StatusRejected, Reason: reason}
}

// Handler applies one op on tx. A non-nil error is an unexpected failure and
// rolls the op back; a rejected Result is committed with the applied_ops row.
type Handler func(ctx context.Context, tx pgx.Tx, op Op) (Result, error)

// Record is one pulled row. Body is the typed OpenAPI record, including type.
type Record struct {
	Seq  int64
	Body any
}

// PullFunc returns up to limit rows with seq > since, including tombstones,
// that are safe to expose (see VisibleSeqSQL).
type PullFunc func(ctx context.Context, tx pgx.Tx, since int64, limit int) ([]Record, error)

// Registry maps op types and pull sources. Later tickets register without
// editing push or pull.
type Registry struct {
	ops   map[string]Handler
	pulls []PullFunc
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{ops: map[string]Handler{}}
}

// RegisterOp maps an op type to its handler.
func (r *Registry) RegisterOp(opType string, h Handler) {
	r.ops[opType] = h
}

// RegisterPull adds a syncable table query.
func (r *Registry) RegisterPull(fn PullFunc) {
	r.pulls = append(r.pulls, fn)
}

// Service applies pushes and serves pulls.
type Service struct {
	pool     *pgxpool.Pool
	db       *store.Store
	registry *Registry
	pushMax  int
	pullMax  int
}

// New returns a sync service. pushMax and pullMax come from config.
func New(pool *pgxpool.Pool, registry *Registry, pushMax, pullMax int) *Service {
	return &Service{pool: pool, db: store.New(pool), registry: registry, pushMax: pushMax, pullMax: pullMax}
}

// PushMax is the configured batch size limit.
func (s *Service) PushMax() int { return s.pushMax }

// PullMax is the configured pull page size limit.
func (s *Service) PullMax() int { return s.pullMax }

func decodePayload(op Op, dest any) error {
	if len(op.Payload) == 0 {
		return fmt.Errorf("payload is required")
	}

	if err := json.Unmarshal(op.Payload, dest); err != nil {
		return fmt.Errorf("payload: %w", err)
	}

	return nil
}
