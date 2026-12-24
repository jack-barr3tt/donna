// Package memory is Donna Memory: the store, hybrid search, embeddings, and
// the MCP server the agent uses (spec §8.7).
package memory

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/store"
)

const (
	ServerName = "memory"
	ServerNote = "Facts Donna keeps about the user. Search before asking who someone is. Update an existing memory rather than creating a duplicate."
)

var (
	// ErrNotFound is returned when the memory does not exist or is deleted.
	ErrNotFound = errors.New("memory not found")
	// ErrInvalid is returned when a write fails validation.
	ErrInvalid = errors.New("invalid memory")
)

// Memory is one stored fact.
type Memory struct {
	ID              uuid.UUID
	Subject         string
	Content         string
	Tags            []string
	Pinned          bool
	Confirmed       bool
	SourceCaptureID *uuid.UUID
	LastUsedAt      *time.Time
	UseCount        int
	ClientTime      time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Seq             int64
	DeletedAt       *time.Time
	Linked          []Linked
}

// Linked is a memory reached one hop through memory_links.
type Linked struct {
	Memory
	Relation string
	FromID   uuid.UUID
	ToID     uuid.UUID
}

// Link is one typed relation between memories.
type Link struct {
	ID        uuid.UUID
	FromID    uuid.UUID
	ToID      uuid.UUID
	Relation  string
	CreatedAt time.Time
	UpdatedAt time.Time
	Seq       int64
	DeletedAt *time.Time
}

// Hit is one search result, with memories linked one hop.
type Hit struct {
	Memory
}

// Query is a search or list request.
type Query struct {
	Text      string
	Confirmed *bool
	Limit     int
	Touch     bool
}

// CreateInput is a new memory. Confirmed and SourceCaptureID come from the
// caller, not from the model.
type CreateInput struct {
	Subject         string
	Content         string
	Tags            []string
	Confirmed       bool
	SourceCaptureID *uuid.UUID
	ClientTime      time.Time
}

// UpdateInput changes stored fields. Nil pointers are left unchanged.
type UpdateInput struct {
	ID         uuid.UUID
	Subject    *string
	Content    *string
	Tags       *[]string
	Confirmed  *bool
	Pinned     *bool
	ClientTime time.Time
}

// Options configures retrieval and the pinned prompt budget.
type Options struct {
	TopK              int
	PinnedTokenBudget int
	Search            string
}

// Service is the memory store used by the MCP server, HTTP API and sync ops.
type Service struct {
	pool       *pgxpool.Pool
	db         *store.Store
	topK       int
	budget     int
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

	if opt.PinnedTokenBudget <= 0 {
		opt.PinnedTokenBudget = 1500
	}

	if opt.Search == "" {
		opt.Search = "hybrid"
	}

	return &Service{
		pool:       pool,
		db:         store.New(pool),
		topK:       opt.TopK,
		budget:     opt.PinnedTokenBudget,
		searchMode: opt.Search,
	}
}

// TopK is memory.retrieval_top_k.
func (s *Service) TopK() int { return s.topK }

// PinnedTokenBudget is memory.pinned_token_budget.
func (s *Service) PinnedTokenBudget() int { return s.budget }

func fromStore(m store.Memory) Memory {
	return Memory{
		ID: m.ID, Subject: m.Subject, Content: m.Content, Tags: m.Tags,
		Pinned: m.Pinned, Confirmed: m.Confirmed, SourceCaptureID: m.SourceCaptureID,
		LastUsedAt: m.LastUsedAt, UseCount: m.UseCount, ClientTime: m.ClientTime,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt, Seq: m.Seq, DeletedAt: m.DeletedAt,
	}
}

func fromStoreList(rows []store.Memory) []Memory {
	out := make([]Memory, len(rows))
	for i, m := range rows {
		out[i] = fromStore(m)
	}

	return out
}

func fromStoreLink(link store.MemoryLink) Link {
	return Link{
		ID: link.ID, FromID: link.FromID, ToID: link.ToID, Relation: link.Relation,
		CreatedAt: link.CreatedAt, UpdatedAt: link.UpdatedAt, Seq: link.Seq, DeletedAt: link.DeletedAt,
	}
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

func tokenCount(s string) int {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return 0
	}

	return (n + 3) / 4
}

func memoryText(m Memory) string {
	return strings.TrimSpace(m.Subject + " " + m.Content + " " + strings.Join(m.Tags, " "))
}

func wrapInvalid(msg string) error {
	return fmt.Errorf("%w: %s", ErrInvalid, msg)
}
