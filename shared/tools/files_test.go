package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestFileArgumentSchemaShowsHandle(t *testing.T) {
	ctx := context.Background()
	env := startFileCatalogue(t, ctx)

	listed := map[string]tools.Tool{}
	for _, tool := range env.cat.Reader().List() {
		listed[tool.Name] = tool
	}

	require.Contains(t, listed, testserver.ToolPhoto)
	assert.Contains(t, string(listed[testserver.ToolPhoto].InputSchema), `"type":"string"`)
	assert.NotContains(t, string(listed[testserver.ToolPhoto].InputSchema), "x-mcp-file")
	assert.Contains(t, string(listed[testserver.ToolAdd].InputSchema), "name")
	assert.NotContains(t, string(listed[testserver.ToolAdd].InputSchema), "x-mcp-file")
}

func TestFileArgumentSendsInlineAndUpload(t *testing.T) {
	ctx := context.Background()
	env := startFileCatalogue(t, ctx)

	inlineID, inlineCap := env.seedAttachment(t, []byte("hi"), "text/plain")
	res, err := env.cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolPhoto,
		Arguments: json.RawMessage(`{"name":"Ada","file":"` + inlineID.String() + `"}`),
		Context:   tools.CallContext{CaptureID: inlineCap.String()},
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "2 byte photo")
	assert.NotContains(t, res.Text, "aGk=")
	require.Len(t, env.pond.Photos(), 1)
	assert.Equal(t, []byte("hi"), env.pond.Photos()[0])

	uploadID, uploadCap := env.seedAttachment(t, []byte("a longer photo payload"), "text/plain")
	res, err = env.cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolPhoto,
		Arguments: json.RawMessage(`{"name":"Bea","file":"` + uploadID.String() + `"}`),
		Context:   tools.CallContext{CaptureID: uploadCap.String()},
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "22 byte photo")
	assert.NotContains(t, res.Text, "/uploads/")
	require.Len(t, env.pond.Photos(), 2)
	assert.Equal(t, []byte("a longer photo payload"), env.pond.Photos()[1])
}

func TestFileArgumentRejectsOtherCaptureAndPurged(t *testing.T) {
	ctx := context.Background()
	env := startFileCatalogue(t, ctx)

	attID, captureID := env.seedAttachment(t, []byte("secret-bytes"), "text/plain")
	_, otherCap := env.seedAttachment(t, []byte("other"), "text/plain")

	_, err := env.cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolPhoto,
		Arguments: json.RawMessage(`{"name":"Ada","file":"` + attID.String() + `"}`),
		Context:   tools.CallContext{CaptureID: otherCap.String()},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not on this capture")
	assert.Empty(t, env.pond.Photos())

	_, err = env.pool.Exec(ctx, `UPDATE attachments SET purged_at = now() WHERE id = $1`, attID)
	require.NoError(t, err)

	_, err = env.cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolPhoto,
		Arguments: json.RawMessage(`{"name":"Ada","file":"` + attID.String() + `"}`),
		Context:   tools.CallContext{CaptureID: captureID.String()},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "purged")
	assert.Empty(t, env.pond.Photos())
}

func TestToolWithoutFileArgumentUnchanged(t *testing.T) {
	ctx := context.Background()
	env := startFileCatalogue(t, ctx)

	res, err := env.cat.Executor().Call(ctx, tools.Call{
		Server:    testserver.ServerName,
		Tool:      testserver.ToolAdd,
		Arguments: json.RawMessage(`{"name":"Ada"}`),
	})
	require.NoError(t, err)
	assert.Contains(t, res.Text, "Ada")
	assert.Equal(t, []string{"Ada"}, env.pond.Ducks())
}

type fileEnv struct {
	pool   *pgxpool.Pool
	cat    *tools.Catalogue
	attSvc *attachments.Service
	caps   *captures.Service
	pond   *testserver.Server
}

func startFileCatalogue(t *testing.T, ctx context.Context) *fileEnv {
	t.Helper()

	pool := testdb.Open(t)
	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	jobClient, err := jobs.New(pool, workers)
	require.NoError(t, err)
	capSvc.SetJobs(jobClient)
	require.NoError(t, jobClient.Start(context.Background()))
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		assert.NoError(t, jobClient.Stop(stopCtx))
	})

	attSvc, err := attachments.New(pool, capSvc, attachments.Options{
		Store:    attachments.NewMemoryStore(),
		MaxBytes: 1 << 20,
	})
	require.NoError(t, err)

	pond := testserver.New()
	httpSrv := httptest.NewServer(pond.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{
		ResultMaxTokens: 2000,
		ReconnectEvery:  time.Hour,
		Files:           tools.CaptureFiles(attSvc),
	})
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: map[string]tools.Allow{
			testserver.ToolSearch: {Access: "pure"},
			testserver.ToolAdd:    {Access: "impure", Approval: "manual"},
			testserver.ToolPhoto:  {Access: "impure", Approval: "manual"},
		},
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	require.NotEmpty(t, cat.Reader().List())

	return &fileEnv{pool: pool, cat: cat, attSvc: attSvc, caps: capSvc, pond: pond}
}

func (e *fileEnv) seedAttachment(t *testing.T, body []byte, contentType string) (uuid.UUID, uuid.UUID) {
	t.Helper()

	captureID := uuid.New()
	attID := uuid.New()
	_, _, err := e.caps.Create(context.Background(), captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		Body:       "gift idea",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Trust:      "trusted",
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "file", ContentType: contentType,
		}},
	})
	require.NoError(t, err)

	_, err = e.attSvc.Upload(context.Background(), attID, captureID, contentType, bytes.NewReader(body), int64(len(body)))
	require.NoError(t, err)

	return attID, captureID
}
