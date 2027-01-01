package mcprunner_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/mcprunner"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestMain(m *testing.M) {
	if os.Getenv("DONNA_MCP_RUNNER_STDIO") == "1" {
		if err := testserver.RunStdio(); err != nil {
			os.Exit(1)
		}

		os.Exit(0)
	}

	os.Exit(m.Run())
}

func TestProbeServesStreamableHTTP(t *testing.T) {
	svc := mcprunner.New(mcprunner.Options{Allow: []string{os.Args[0]}, Timeout: 10 * time.Second})
	t.Cleanup(svc.Close)
	httpSrv := httptest.NewServer(svc.Handler())
	t.Cleanup(httpSrv.Close)

	body, err := json.Marshal(map[string]any{
		"command": os.Args[0],
		"env":     map[string]string{"DONNA_MCP_RUNNER_STDIO": "1"},
	})
	require.NoError(t, err)

	resp, err := http.Post(httpSrv.URL+"/probe", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var started struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&started))
	require.NotEmpty(t, started.ID)
	require.Equal(t, "/probes/"+started.ID+"/mcp", started.URL)

	cat := tools.New(tools.Options{CallTimeout: 10 * time.Second})
	got, err := cat.Probe(t.Context(), tools.ProbeInput{
		URL:       httpSrv.URL + started.URL,
		Transport: tools.TransportStreamableHTTP,
	})
	require.NoError(t, err)
	assert.Equal(t, tools.TransportStreamableHTTP, got.Transport)
	assert.Equal(t, "none", got.Auth)
	require.NotEmpty(t, got.Tools)

	del, err := http.NewRequest(http.MethodDelete, httpSrv.URL+"/probes/"+started.ID, nil)
	require.NoError(t, err)

	delResp, err := http.DefaultClient.Do(del)
	require.NoError(t, err)
	t.Cleanup(func() { _ = delResp.Body.Close() })
	assert.Equal(t, http.StatusNoContent, delResp.StatusCode)

	names := make([]string, 0, len(got.Tools))
	for _, tool := range got.Tools {
		names = append(names, tool.Name)
	}

	assert.Contains(t, names, testserver.ToolSearch)
}

func TestProbeRejectsUnknownCommand(t *testing.T) {
	svc := mcprunner.New(mcprunner.Options{})
	httpSrv := httptest.NewServer(svc.Handler())
	t.Cleanup(httpSrv.Close)

	resp, err := http.Post(httpSrv.URL+"/probe", "application/json", bytes.NewReader([]byte(`{"command":"bash"}`)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSavedServerProxiesMCP(t *testing.T) {
	pool := testdb.Open(t)
	store := tools.NewStore(pool, nil)

	svc := mcprunner.New(mcprunner.Options{
		Store:   store,
		Allow:   []string{os.Args[0]},
		Poll:    50 * time.Millisecond,
		Timeout: 10 * time.Second,
	})
	t.Cleanup(svc.Close)

	httpSrv := httptest.NewServer(svc.Handler())
	t.Cleanup(httpSrv.Close)

	_, err := store.Create(t.Context(), tools.SaveServer{
		Name:      "pond",
		URL:       httpSrv.URL + "/servers/pond/mcp",
		Transport: tools.TransportStdio,
		Command:   os.Args[0],
		Env:       []tools.EnvVar{{Name: "DONNA_MCP_RUNNER_STDIO", Value: "1"}},
		Trust:     "trusted",
		Tools:     allowRecords(),
	})
	require.NoError(t, err)
	require.NoError(t, svc.Start(t.Context()))

	require.Eventually(t, func() bool {
		resp, getErr := http.Get(httpSrv.URL + "/servers/pond/mcp")
		if getErr != nil {
			return false
		}

		_ = resp.Body.Close()

		return resp.StatusCode != http.StatusBadGateway
	}, 2*time.Second, 20*time.Millisecond)

	cat := tools.New(tools.Options{
		Store:          store,
		CallTimeout:    10 * time.Second,
		ReconnectEvery: time.Hour,
	})
	require.NoError(t, cat.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	require.Eventually(t, func() bool {
		for _, status := range cat.Status() {
			if status.Name == "pond" && status.Healthy {
				return true
			}
		}

		return false
	}, 10*time.Second, 50*time.Millisecond)
}

func allowRecords() []tools.ToolRecord {
	allow := testserver.AllowList()

	out := make([]tools.ToolRecord, 0, len(allow))
	for name, item := range allow {
		out = append(out, tools.ToolRecord{
			Name:     name,
			Access:   item.Access,
			Approval: item.Approval,
			Enabled:  true,
		})
	}

	return out
}
