// Package memory is Donna Memory: the store, hybrid search, embeddings, and
// the MCP server the agent uses.
package memory

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
)

var (
	// ErrNotFound is returned when the memory does not exist or is deleted.
	ErrNotFound = errors.New("memory not found")
	// ErrLinkNotFound is returned when the memory link does not exist or is deleted.
	ErrLinkNotFound = errors.New("memory link not found")
	// ErrInvalid is returned when a write fails validation.
	ErrInvalid = errors.New("invalid memory")
)

// Memory is one stored fact.
type Memory struct {
	store.Memory
	Linked []Linked
}

// Linked is a memory reached one hop through memory_links.
type Linked struct {
	Memory
	LinkID   uuid.UUID
	Relation string
	FromID   uuid.UUID
	ToID     uuid.UUID
}

// Link is one typed relation between memories.
type Link = store.MemoryLink

// Hit is one search result, with memories linked one hop.
// Score is cosine similarity for hybrid search and ts_rank for full-text.
type Hit struct {
	Memory
	Score float64
}

// Query is a search or list request. Touch records agent retrieval on matching
// memories; Memory-screen queries leave it unset.
type Query struct {
	Text   string
	Limit  int
	Offset int
	After  *store.MemoryAfter
	Touch  bool
}

// CreateInput is a new memory. SourceThreadID comes from the caller, not from the model.
type CreateInput struct {
	Content        string
	Tags           []string
	SourceThreadID *uuid.UUID
	ClientTime     time.Time
}

// UpdateInput changes stored fields. Nil pointers are left unchanged.
type UpdateInput struct {
	ID         uuid.UUID
	Content    *string
	Tags       *[]string
	ClientTime time.Time
}

// Options configures retrieval.
type Options struct {
	TopK   int
	Search string
}

// Service is the memory store used by the MCP server, HTTP API and sync ops.
type Service struct {
	pool       *pgxpool.Pool
	db         *store.Store
	topK       int
	searchMode string
	jobs       *jobs.Client
	embedder   func() inference.Embedder
	embedModel func() string
}

// New returns a memory service. Hybrid search starts once an embedder is set.
func New(pool *pgxpool.Pool, opt Options) *Service {
	if opt.TopK <= 0 {
		opt.TopK = 15
	}

	if opt.Search == "" {
		opt.Search = "hybrid"
	}

	return &Service{
		pool:       pool,
		db:         store.New(pool),
		topK:       opt.TopK,
		searchMode: opt.Search,
	}
}

// TopK is memory.retrieval_top_k.
func (s *Service) TopK() int { return s.topK }

func fromStore(m store.Memory) Memory {
	return Memory{Memory: m}
}

func fromStoreList(rows []store.Memory) []Memory {
	out := make([]Memory, len(rows))
	for i, m := range rows {
		out[i] = fromStore(m)
	}

	return out
}

func cleanTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}

	out := make([]string, 0, len(tags))
	seen := map[string]bool{}

	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}

		seen[tag] = true
		out = append(out, tag)
	}

	return out
}

func wrapInvalid(msg string) error {
	return fmt.Errorf("%w: %s", ErrInvalid, msg)
}
