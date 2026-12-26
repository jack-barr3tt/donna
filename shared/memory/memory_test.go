package memory_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/memory"
	memserver "github.com/jack-barr3tt/donna/shared/servers/memory"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func TestSearchRecordsUseWithoutChangingUpdatedAt(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15})
	ctx := context.Background()

	older, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	newer, err := svc.Create(ctx, memory.CreateInput{
		Content: "The user lives in Manchester.",
	})
	require.NoError(t, err)

	before, err := svc.List(ctx, memory.Query{})
	require.NoError(t, err)
	require.Len(t, before, 2)

	found, err := svc.Search(ctx, memory.Query{Text: "Priya", Touch: true})
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, older.ID, found[0].ID)

	got, err := svc.Get(ctx, older.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, got.UseCount)
	require.NotNil(t, got.LastUsedAt)
	assert.True(t, got.UpdatedAt.Equal(older.UpdatedAt))

	untouched, err := svc.Get(ctx, newer.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, untouched.UseCount)
	assert.Nil(t, untouched.LastUsedAt)
	assert.True(t, untouched.UpdatedAt.Equal(newer.UpdatedAt))

	after, err := svc.List(ctx, memory.Query{})
	require.NoError(t, err)
	require.Len(t, after, 2)
	assert.Equal(t, before[0].ID, after[0].ID)
	assert.Equal(t, before[1].ID, after[1].ID)
}

func TestSearchWithoutTouchLeavesUseCount(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15})
	ctx := context.Background()

	created, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	found, err := svc.Search(ctx, memory.Query{Text: "Priya"})
	require.NoError(t, err)
	require.Len(t, found, 1)

	got, err := svc.Get(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, got.UseCount)
	assert.Nil(t, got.LastUsedAt)
	assert.True(t, got.UpdatedAt.Equal(created.UpdatedAt))
}

func TestSearchReturnsLinked(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15})
	ctx := context.Background()

	priya, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university; lives in York.",
	})
	require.NoError(t, err)

	york, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya lives in York.",
	})
	require.NoError(t, err)

	_, err = svc.Link(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)

	found, err := svc.Search(ctx, memory.Query{Text: "Priya university"})
	require.NoError(t, err)
	require.NotEmpty(t, found)
	assert.Equal(t, priya.ID, found[0].ID)
	require.Len(t, found[0].Linked, 1)
	assert.Equal(t, york.ID, found[0].Linked[0].ID)
	assert.Equal(t, "lives_in", found[0].Linked[0].Relation)
	assert.Equal(t, priya.ID, found[0].Linked[0].FromID)
	assert.Equal(t, york.ID, found[0].Linked[0].ToID)
	assert.NotEqual(t, uuid.Nil, found[0].Linked[0].LinkID)

	yorkGot, err := svc.Get(ctx, york.ID)
	require.NoError(t, err)
	require.Len(t, yorkGot.Linked, 1)
	assert.Equal(t, priya.ID, yorkGot.Linked[0].ID)
	assert.Equal(t, found[0].Linked[0].LinkID, yorkGot.Linked[0].LinkID)
	assert.Equal(t, priya.ID, yorkGot.Linked[0].FromID)
	assert.Equal(t, york.ID, yorkGot.Linked[0].ToID)

	raw := memory.FormatHits(found)
	assert.Contains(t, raw, york.ID.String())
	assert.Contains(t, raw, `"from":"`+priya.ID.String()+`"`)
	assert.Contains(t, raw, `"to":"`+york.ID.String()+`"`)
}

func TestUnlinkRemovesLiveLink(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15})
	ctx := context.Background()

	priya, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	york, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya lives in York.",
	})
	require.NoError(t, err)

	link, err := svc.Link(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)

	require.NoError(t, svc.Unlink(ctx, link.ID))

	got, err := svc.Get(ctx, priya.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Linked)

	yorkGot, err := svc.Get(ctx, york.ID)
	require.NoError(t, err)
	assert.Empty(t, yorkGot.Linked)

	err = svc.Unlink(ctx, link.ID)
	require.ErrorIs(t, err, memory.ErrLinkNotFound)

	relinked, err := svc.Link(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)
	assert.NotEqual(t, link.ID, relinked.ID)

	_, err = svc.UnlinkRelation(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)

	got, err = svc.Get(ctx, priya.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Linked)
}

func TestUnlinkToolRemovesLink(t *testing.T) {
	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	priya, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	york, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya lives in York.",
	})
	require.NoError(t, err)

	link, err := svc.Link(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)

	cat := startMemoryTools(t, svc)

	res, err := cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolUnlink,
		Arguments: json.RawMessage(`{"id":"` + link.ID.String() + `"}`),
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	got, err := svc.Get(ctx, priya.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Linked)

	_, err = svc.Link(ctx, priya.ID, york.ID, "lives_in")
	require.NoError(t, err)

	res, err = cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolUnlink,
		Arguments: json.RawMessage(`{"from":"` + priya.ID.String() + `","to":"` + york.ID.String() + `","relation":"lives_in"}`),
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	got, err = svc.Get(ctx, priya.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Linked)
}

func TestCreateStoresSourceCaptureID(t *testing.T) {
	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
	allow := map[string]tools.Allow{}

	for name, item := range memserver.Allow() {
		allow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	httpSrv := httptest.NewServer(svc.Handler())
	t.Cleanup(httpSrv.Close)
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  memserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  memserver.ServerNote,
		Tools: allow,
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	captureID := uuid.New()
	res, err := cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolCreate,
		Arguments: json.RawMessage(`{"content":"Priya is a friend from university."}`),
		Context: tools.CallContext{
			CaptureID: captureID.String(),
		},
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Text), &created))

	id, err := uuid.Parse(created.ID)
	require.NoError(t, err)
	got, err := svc.Get(ctx, id)
	require.NoError(t, err)
	require.NotNil(t, got.SourceCaptureID)
	assert.Equal(t, captureID, *got.SourceCaptureID)
}

func TestSearchMatchesToolJSON(t *testing.T) {
	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	_, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	found, err := svc.Search(ctx, memory.Query{Text: "Priya"})
	require.NoError(t, err)

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
	allow := map[string]tools.Allow{}

	for name, item := range memserver.Allow() {
		allow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	httpSrv := httptest.NewServer(svc.Handler())
	t.Cleanup(httpSrv.Close)
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  memserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  memserver.ServerNote,
		Tools: allow,
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolSearch,
		Arguments: json.RawMessage(`{"query":"Priya"}`),
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	var toolOut struct {
		Memories []struct {
			ID      string   `json:"id"`
			Content string   `json:"content"`
			Score   *float64 `json:"score"`
		} `json:"memories"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Text), &toolOut))
	require.Len(t, toolOut.Memories, len(found))
	assert.Equal(t, found[0].ID.String(), toolOut.Memories[0].ID)
	assert.Equal(t, found[0].Content, toolOut.Memories[0].Content)
	require.NotNil(t, toolOut.Memories[0].Score)
	assert.InDelta(t, found[0].Score, *toolOut.Memories[0].Score, 0.0001)
	assert.Greater(t, found[0].Score, 0.0)

	got, err := svc.Get(ctx, found[0].ID)
	require.NoError(t, err)
	assert.Equal(t, 1, got.UseCount)
	require.NotNil(t, got.LastUsedAt)
}

func TestCreateReturnsCloseMatches(t *testing.T) {
	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	existing, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	_, err = svc.Create(ctx, memory.CreateInput{
		Content: "The user lives in Manchester.",
	})
	require.NoError(t, err)

	cat := startMemoryTools(t, svc)

	res, err := cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolCreate,
		Arguments: json.RawMessage(`{"content":"Priya is a friend from university."}`),
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	var blocked struct {
		ID         string `json:"id"`
		Note       string `json:"note"`
		Candidates []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"candidates"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Text), &blocked))
	assert.Empty(t, blocked.ID)
	assert.NotEmpty(t, blocked.Note)
	require.NotEmpty(t, blocked.Candidates)
	assert.Equal(t, existing.ID.String(), blocked.Candidates[0].ID)
	assert.Equal(t, existing.Content, blocked.Candidates[0].Content)

	listed, err := svc.List(ctx, memory.Query{})
	require.NoError(t, err)
	assert.Len(t, listed, 2)

	forced, err := cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolCreate,
		Arguments: json.RawMessage(`{"content":"Priya is a friend from university.","force":true}`),
	})
	require.NoError(t, err)
	assert.False(t, forced.IsError, forced.Text)

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(forced.Text), &created))
	assert.NotEmpty(t, created.ID)

	listed, err = svc.List(ctx, memory.Query{})
	require.NoError(t, err)
	assert.Len(t, listed, 3)
}

func TestCreateIgnoresDeletedCloseMatches(t *testing.T) {
	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	existing, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)
	require.NoError(t, svc.Delete(ctx, existing.ID, time.Time{}))

	cat := startMemoryTools(t, svc)

	res, err := cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolCreate,
		Arguments: json.RawMessage(`{"content":"Priya is a friend from university."}`),
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Text), &created))
	assert.NotEmpty(t, created.ID)

	listed, err := svc.List(ctx, memory.Query{})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, created.ID, listed[0].ID.String())
}

func TestCreateAllowsUnrelatedMemory(t *testing.T) {
	pool := testdb.Open(t)
	svc := memory.New(pool, memory.Options{TopK: 15})
	ctx := context.Background()

	_, err := svc.Create(ctx, memory.CreateInput{
		Content: "Priya is a friend from university.",
	})
	require.NoError(t, err)

	cat := startMemoryTools(t, svc)

	res, err := cat.Executor().Call(ctx, tools.Call{
		Server:    memserver.ServerName,
		Tool:      memserver.ToolCreate,
		Arguments: json.RawMessage(`{"content":"The user lives in Manchester."}`),
	})
	require.NoError(t, err)
	assert.False(t, res.IsError, res.Text)

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Text), &created))
	assert.NotEmpty(t, created.ID)

	listed, err := svc.List(ctx, memory.Query{})
	require.NoError(t, err)
	assert.Len(t, listed, 2)
}

func TestOlderClientTimeLoses(t *testing.T) {
	svc := startMemory(t, memory.Options{TopK: 15})
	ctx := context.Background()

	created, err := svc.Create(ctx, memory.CreateInput{
		Content:    "The user lives in Manchester.",
		ClientTime: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	newer := "Lives in York."
	updated, err := svc.Update(ctx, memory.UpdateInput{
		ID: created.ID, Content: &newer,
		ClientTime: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	assert.Equal(t, newer, updated.Content)

	older := "Lives in Leeds."
	lost, err := svc.Update(ctx, memory.UpdateInput{
		ID: created.ID, Content: &older,
		ClientTime: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	assert.Equal(t, newer, lost.Content)
}

func startMemory(t *testing.T, opt memory.Options) *memory.Service {
	t.Helper()
	return memory.New(testdb.Open(t), opt)
}

func startMemoryTools(t *testing.T, svc *memory.Service) *tools.Catalogue {
	t.Helper()

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
	allow := map[string]tools.Allow{}

	for name, item := range memserver.Allow() {
		allow[name] = tools.Allow{Access: item.Access, Approval: item.Approval}
	}

	httpSrv := httptest.NewServer(svc.Handler())
	t.Cleanup(httpSrv.Close)
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  memserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  memserver.ServerNote,
		Tools: allow,
	}))
	require.NoError(t, cat.Start(context.Background()))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	return cat
}
