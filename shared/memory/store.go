package memory

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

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
// A limit of 0 or less returns every live memory.
func (s *Service) List(ctx context.Context, q Query) ([]Memory, error) {
	rows, err := s.db.ListMemories(ctx, q.Limit, q.After)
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

// Count returns how many live memories exist.
func (s *Service) Count(ctx context.Context) (int, error) {
	return s.db.CountMemories(ctx)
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

// Using returns a service that runs on st.
func (s *Service) Using(st *store.Store) *Service {
	c := *s
	c.db = st

	return &c
}

func (s *Service) inTx(ctx context.Context, fn func(*Service) error) error {
	return s.db.InTx(ctx, func(st *store.Store) error {
		return fn(s.Using(st))
	})
}

// Create inserts a memory.
func (s *Service) Create(ctx context.Context, in CreateInput) (Memory, error) {
	return store.InTx(ctx, s.db, func(st *store.Store) (Memory, error) {
		return s.Using(st).create(ctx, in)
	})
}

func (s *Service) create(ctx context.Context, in CreateInput) (Memory, error) {
	in.Content = strings.TrimSpace(in.Content)
	in.Tags = cleanTags(in.Tags)

	if in.Content == "" {
		return Memory{}, wrapInvalid("content is required")
	}

	if in.ClientTime.IsZero() {
		in.ClientTime = time.Now().UTC()
	}

	id := uuid.New()

	if err := s.db.InsertMemory(ctx, store.MemoryInsert{
		ID: id, Content: in.Content, Tags: in.Tags,
		SourceThreadID: in.SourceThreadID, ClientTime: in.ClientTime,
	}); err != nil {
		return Memory{}, err
	}

	if err := s.enqueueEmbed(ctx, id); err != nil {
		return Memory{}, err
	}

	return s.getMemory(ctx, s.db, id)
}

// Update changes a memory. An older client_time is ignored.
func (s *Service) Update(ctx context.Context, in UpdateInput) (Memory, error) {
	return store.InTx(ctx, s.db, func(st *store.Store) (Memory, error) {
		return s.Using(st).update(ctx, in)
	})
}

func (s *Service) update(ctx context.Context, in UpdateInput) (Memory, error) {
	if in.ID == uuid.Nil {
		return Memory{}, wrapInvalid("id is required")
	}

	if in.Content == nil && in.Tags == nil {
		return Memory{}, wrapInvalid("no fields to update")
	}

	current, err := s.getMemory(ctx, s.db, in.ID)
	if err != nil {
		return Memory{}, err
	}

	if in.ClientTime.IsZero() {
		in.ClientTime = time.Now().UTC()
	}

	if in.ClientTime.Before(current.ClientTime) {
		if err := s.attachLinks(ctx, s.db, []*Memory{&current}); err != nil {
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

	if err := s.db.UpdateMemory(ctx, store.MemoryUpdate{
		ID: in.ID, Content: content, Tags: tags,
		ClientTime: in.ClientTime, Reembed: reembed,
	}); err != nil {
		return Memory{}, err
	}

	if reembed {
		if err := s.enqueueEmbed(ctx, in.ID); err != nil {
			return Memory{}, err
		}
	}

	m, err := s.getMemory(ctx, s.db, in.ID)
	if err != nil {
		return Memory{}, err
	}

	if err := s.attachLinks(ctx, s.db, []*Memory{&m}); err != nil {
		return Memory{}, err
	}

	return m, nil
}

// Delete tombstones a memory and its links. An older client_time is ignored.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, clientTime time.Time) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.delete(ctx, id, clientTime)
	})
}

func (s *Service) delete(ctx context.Context, id uuid.UUID, clientTime time.Time) error {
	current, err := s.getMemory(ctx, s.db, id)
	if err != nil {
		return err
	}

	if clientTime.IsZero() {
		clientTime = time.Now().UTC()
	}

	if clientTime.Before(current.ClientTime) {
		return nil
	}

	if err := s.db.DeleteMemory(ctx, id, clientTime); err != nil {
		return err
	}

	return s.db.DeleteMemoryLinks(ctx, id)
}

// Link records a typed relation. Linking the same pair and relation again is a no-op.
func (s *Service) Link(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
	return store.InTx(ctx, s.db, func(st *store.Store) (Link, error) {
		return s.Using(st).link(ctx, from, to, relation)
	})
}

func (s *Service) link(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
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

	if _, err := s.getMemory(ctx, s.db, from); err != nil {
		return Link{}, err
	}

	if _, err := s.getMemory(ctx, s.db, to); err != nil {
		return Link{}, err
	}

	existing, ok, err := s.db.GetMemoryLink(ctx, from, to, relation)
	if err != nil {
		return Link{}, err
	}

	if ok {
		return existing, nil
	}

	id := uuid.New()
	if err := s.db.InsertMemoryLink(ctx, id, from, to, relation); err != nil {
		return Link{}, err
	}

	link, err := s.db.GetMemoryLinkByID(ctx, id)
	if err != nil {
		return Link{}, err
	}

	return link, nil
}

// Unlink tombstones one live link by ID.
func (s *Service) Unlink(ctx context.Context, id uuid.UUID) error {
	return s.inTx(ctx, func(s *Service) error {
		return s.unlink(ctx, id)
	})
}

// UnlinkRelation tombstones the live link for a pair and relation.
func (s *Service) UnlinkRelation(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
	return store.InTx(ctx, s.db, func(st *store.Store) (Link, error) {
		return s.Using(st).unlinkRelation(ctx, from, to, relation)
	})
}

func (s *Service) unlink(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return wrapInvalid("id is required")
	}

	if _, err := s.db.GetLiveMemoryLinkByID(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrLinkNotFound
		}

		return err
	}

	if err := s.db.DeleteMemoryLink(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrLinkNotFound
		}

		return err
	}

	return nil
}

func (s *Service) unlinkRelation(ctx context.Context, from, to uuid.UUID, relation string) (Link, error) {
	relation = strings.TrimSpace(relation)

	if from == uuid.Nil || to == uuid.Nil {
		return Link{}, wrapInvalid("from and to are required")
	}

	if relation == "" {
		return Link{}, wrapInvalid("relation is required")
	}

	existing, ok, err := s.db.GetMemoryLink(ctx, from, to, relation)
	if err != nil {
		return Link{}, err
	}

	if !ok {
		return Link{}, ErrLinkNotFound
	}

	if err := s.unlink(ctx, existing.ID); err != nil {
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
