package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jack-barr3tt/donna/shared/store"
)

// Get returns one live memory, with linked memories.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Memory, error) {
	m, err := s.getMemory(ctx, s.db, id)
	if err != nil {
		return Memory{}, err
	}

	if err := s.attachLinks(ctx, s.db, []*Memory{&m}); err != nil {
		return Memory{}, err
	}

	return m, nil
}

// List returns live memories, newest first.
func (s *Service) List(ctx context.Context, q Query) ([]Memory, error) {
	rows, err := s.db.ListMemories(ctx)
	if err != nil {
		return nil, err
	}

	out := fromStoreList(rows)

	ptrs := make([]*Memory, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}

	if err := s.attachLinks(ctx, s.db, ptrs); err != nil {
		return nil, err
	}

	return out, nil
}

// Search finds memories with the configured searcher, then attaches links.
func (s *Service) Search(ctx context.Context, q Query) ([]Hit, error) {
	if q.Limit <= 0 {
		q.Limit = s.topK
	}

	found, err := s.searchMemories(ctx, q)
	if err != nil {
		return nil, err
	}

	if q.Touch && strings.TrimSpace(q.Text) != "" && len(found) > 0 {
		ids := make([]uuid.UUID, len(found))
		for i, hit := range found {
			ids[i] = hit.ID
		}

		if err := s.touch(ctx, ids); err != nil {
			return nil, err
		}
	}

	ptrs := make([]*Memory, len(found))
	for i := range found {
		ptrs[i] = &found[i].Memory
	}

	if err := s.attachLinks(ctx, s.db, ptrs); err != nil {
		return nil, err
	}

	return found, nil
}

// CreateChecked stores a memory unless close matches exist and force is false.
// Candidates are returned without inserting when a close match is found.
func (s *Service) CreateChecked(ctx context.Context, in CreateInput, force bool) (Memory, []Memory, error) {
	if !force {
		candidates, err := s.CloseMatches(ctx, in.Content, in.Tags)
		if err != nil {
			return Memory{}, nil, err
		}

		if len(candidates) > 0 {
			return Memory{}, candidates, nil
		}
	}

	m, err := s.Create(ctx, in)
	if err != nil {
		return Memory{}, nil, err
	}

	return m, nil, nil
}

// Create inserts a memory.
func (s *Service) Create(ctx context.Context, in CreateInput) (Memory, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Memory{}, fmt.Errorf("begin create memory: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	m, err := s.create(ctx, tx, in)
	if err != nil {
		return Memory{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Memory{}, fmt.Errorf("commit create memory: %w", err)
	}

	return m, nil
}

// CreateTx inserts a memory on tx.
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, in CreateInput) (Memory, error) {
	return s.create(ctx, tx, in)
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, in CreateInput) (Memory, error) {
	in.Content = strings.TrimSpace(in.Content)
	in.Tags = cleanTags(in.Tags)

	if in.Content == "" {
		return Memory{}, wrapInvalid("content is required")
	}

	if in.ClientTime.IsZero() {
		in.ClientTime = time.Now().UTC()
	}

	id := uuid.New()
	st := s.db.Using(tx)

	if err := st.InsertMemory(ctx, store.MemoryInsert{
		ID: id, Content: in.Content, Tags: in.Tags,
		SourceCaptureID: in.SourceCaptureID, ClientTime: in.ClientTime,
	}); err != nil {
		return Memory{}, err
	}

	if err := s.enqueueEmbed(ctx, tx, id); err != nil {
		return Memory{}, err
	}

	return s.getMemory(ctx, st, id)
}

// Update changes a memory. An older client_time is ignored.
func (s *Service) Update(ctx context.Context, in UpdateInput) (Memory, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Memory{}, fmt.Errorf("begin update memory: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	m, err := s.update(ctx, tx, in)
	if err != nil {
		return Memory{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Memory{}, fmt.Errorf("commit update memory: %w", err)
	}

	return m, nil
}

// UpdateTx changes a memory on tx.
func (s *Service) UpdateTx(ctx context.Context, tx pgx.Tx, in UpdateInput) (Memory, error) {
	return s.update(ctx, tx, in)
}

func (s *Service) update(ctx context.Context, tx pgx.Tx, in UpdateInput) (Memory, error) {
	st := s.db.Using(tx)

	if in.ID == uuid.Nil {
		return Memory{}, wrapInvalid("id is required")
	}

	if in.Content == nil && in.Tags == nil {
		return Memory{}, wrapInvalid("no fields to update")
	}

	current, err := s.getMemory(ctx, st, in.ID)
	if err != nil {
		return Memory{}, err
	}

	if in.ClientTime.IsZero() {
		in.ClientTime = time.Now().UTC()
	}

	if in.ClientTime.Before(current.ClientTime) {
		if err := s.attachLinks(ctx, st, []*Memory{&current}); err != nil {
			return Memory{}, err
		}

		return current, nil
	}

	content := current.Content
	if in.Content != nil {
		content = strings.TrimSpace(*in.Content)
		if content == "" {
			return Memory{}, wrapInvalid("content is required")
		}
	}

	tags := current.Tags
	if in.Tags != nil {
		tags = cleanTags(*in.Tags)
	}

	reembed := textChanged(in) && (content != current.Content || !sameTags(tags, current.Tags))

	if err := st.UpdateMemory(ctx, store.MemoryUpdate{
		ID: in.ID, Content: content, Tags: tags,
		ClientTime: in.ClientTime, Reembed: reembed,
	}); err != nil {
		return Memory{}, err
	}

	if reembed {
		if err := s.enqueueEmbed(ctx, tx, in.ID); err != nil {
			return Memory{}, err
		}
	}

	m, err := s.getMemory(ctx, st, in.ID)
	if err != nil {
		return Memory{}, err
	}

	if err := s.attachLinks(ctx, st, []*Memory{&m}); err != nil {
		return Memory{}, err
	}

	return m, nil
}

// Delete tombstones a memory and its links. An older client_time is ignored.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, clientTime time.Time) error {
	return s.delete(ctx, s.db, id, clientTime)
}

// DeleteTx tombstones a memory on tx.
func (s *Service) DeleteTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, clientTime time.Time) error {
	return s.delete(ctx, s.db.Using(tx), id, clientTime)
}

func (s *Service) delete(ctx context.Context, st *store.Store, id uuid.UUID, clientTime time.Time) error {
	current, err := s.getMemory(ctx, st, id)
	if err != nil {
		return err
	}

	if clientTime.IsZero() {
		clientTime = time.Now().UTC()
	}

	if clientTime.Before(current.ClientTime) {
		return nil
	}

	if err := st.DeleteMemory(ctx, id, clientTime); err != nil {
		return err
	}

	return st.DeleteMemoryLinks(ctx, id)
}

// Link records a typed relation. Linking the same pair and relation again is a no-op.
func (s *Service) Link(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
	return s.link(ctx, s.db, from, to, relation)
}

// LinkTx records a typed relation on tx.
func (s *Service) LinkTx(ctx context.Context, tx pgx.Tx, from, to uuid.UUID, relation string) (Link, error) {
	return s.link(ctx, s.db.Using(tx), from, to, relation)
}

func (s *Service) link(ctx context.Context, st *store.Store, from, to uuid.UUID, relation string) (Link, error) {
	relation = strings.TrimSpace(relation)

	if from == uuid.Nil || to == uuid.Nil {
		return Link{}, wrapInvalid("from and to are required")
	}

	if from == to {
		return Link{}, wrapInvalid("cannot link a memory to itself")
	}

	if relation == "" {
		return Link{}, wrapInvalid("relation is required")
	}

	if _, err := s.getMemory(ctx, st, from); err != nil {
		return Link{}, err
	}

	if _, err := s.getMemory(ctx, st, to); err != nil {
		return Link{}, err
	}

	existing, ok, err := st.GetMemoryLink(ctx, from, to, relation)
	if err != nil {
		return Link{}, err
	}

	if ok {
		return existing, nil
	}

	id := uuid.New()
	if err := st.InsertMemoryLink(ctx, id, from, to, relation); err != nil {
		return Link{}, err
	}

	link, err := st.GetMemoryLinkByID(ctx, id)
	if err != nil {
		return Link{}, err
	}

	return link, nil
}

// Unlink tombstones one live link by ID.
func (s *Service) Unlink(ctx context.Context, id uuid.UUID) error {
	return s.unlink(ctx, s.db, id)
}

// UnlinkTx tombstones one live link on tx.
func (s *Service) UnlinkTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return s.unlink(ctx, s.db.Using(tx), id)
}

// UnlinkRelation tombstones the live link for a pair and relation.
func (s *Service) UnlinkRelation(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
	return s.unlinkRelation(ctx, s.db, from, to, relation)
}

func (s *Service) unlink(ctx context.Context, st *store.Store, id uuid.UUID) error {
	if id == uuid.Nil {
		return wrapInvalid("id is required")
	}

	if _, err := st.GetLiveMemoryLinkByID(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrLinkNotFound
		}

		return err
	}

	if err := st.DeleteMemoryLink(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrLinkNotFound
		}

		return err
	}

	return nil
}

func (s *Service) unlinkRelation(ctx context.Context, st *store.Store, from, to uuid.UUID, relation string) (Link, error) {
	relation = strings.TrimSpace(relation)

	if from == uuid.Nil || to == uuid.Nil {
		return Link{}, wrapInvalid("from and to are required")
	}

	if relation == "" {
		return Link{}, wrapInvalid("relation is required")
	}

	existing, ok, err := st.GetMemoryLink(ctx, from, to, relation)
	if err != nil {
		return Link{}, err
	}

	if !ok {
		return Link{}, ErrLinkNotFound
	}

	if err := s.unlink(ctx, st, existing.ID); err != nil {
		return Link{}, err
	}

	return existing, nil
}

func (s *Service) touch(ctx context.Context, ids []uuid.UUID) error {
	return s.db.TouchMemories(ctx, ids)
}

func (s *Service) getMemory(ctx context.Context, st *store.Store, id uuid.UUID) (Memory, error) {
	m, err := st.GetMemory(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Memory{}, ErrNotFound
	}

	if err != nil {
		return Memory{}, err
	}

	return fromStore(m), nil
}

func (s *Service) attachLinks(ctx context.Context, st *store.Store, memories []*Memory) error {
	if len(memories) == 0 {
		return nil
	}

	ids := make([]uuid.UUID, len(memories))
	byID := make(map[uuid.UUID]*Memory, len(memories))

	for i, m := range memories {
		ids[i] = m.ID
		byID[m.ID] = m
		m.Linked = []Linked{}
	}

	rows, err := st.ListMemoryLinks(ctx, ids)
	if err != nil {
		return err
	}

	for _, row := range rows {
		linked := fromStore(row.Linked)

		item := Linked{Memory: linked, LinkID: row.ID, Relation: row.Relation, FromID: row.FromID, ToID: row.ToID}
		if owner, ok := byID[row.FromID]; ok && row.FromID != linked.ID {
			owner.Linked = append(owner.Linked, item)
		}

		if owner, ok := byID[row.ToID]; ok && row.ToID != linked.ID {
			owner.Linked = append(owner.Linked, item)
		}
	}

	return nil
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}
