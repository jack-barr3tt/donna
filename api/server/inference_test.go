package api_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
	"github.com/jack-barr3tt/donna/shared/apitypes"
	"github.com/jack-barr3tt/donna/shared/auth"
	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestInferenceSettingsAPI(t *testing.T) {
	pool := testdb.Open(t)
	devices, key := testAccount(t, pool)

	chatSrv := inferenceModelsServer(t, "chat-a")
	embedSrv := inferenceModelsServer(t, "embed-a")
	summarySrv := inferenceModelsServer(t, "summary-a")
	runtime := startAPIRuntime(t, pool, chatSrv.URL+"/v1", embedSrv.URL+"/v1", summarySrv.URL+"/v1")

	app := api.NewApp()
	app.Use(auth.Middleware(devices, api.RequiresAuth, api.OperationID))
	srv := api.NewServer(nil, devices, nil, nil)
	srv.SetDatabase(pool)
	srv.SetInference(runtime.ChatProbe(), runtime.SummaryProbe(), runtime.EmbeddingProbe())
	srv.SetInferenceRuntime(runtime)
	api.RegisterHandlers(app, srv)

	unauth := request(t, app, http.MethodGet, "/api/inference", "", nil)
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	got := request(t, app, http.MethodGet, "/api/inference", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, got.StatusCode, got.Body)

	var settings apitypes.InferenceSettings
	require.NoError(t, json.Unmarshal([]byte(got.Body), &settings))
	assert.Equal(t, chatSrv.URL+"/v1", settings.ChatBaseUrl)
	assert.Equal(t, embedSrv.URL+"/v1", settings.EmbeddingBaseUrl)
	assert.Equal(t, summarySrv.URL+"/v1", settings.SummaryBaseUrl)
	assert.False(t, settings.ChatKeySet)
	assert.False(t, settings.EmbeddingKeySet)
	assert.False(t, settings.SummaryKeySet)
	assert.NotContains(t, got.Body, "sk-")

	chatPlain := "chat-from-settings"
	embedPlain := "embed-from-settings"
	summaryPlain := "summary-from-settings"
	put := request(t, app, http.MethodPut, "/api/inference", "Bearer "+key, map[string]any{
		"chat_base_url":      chatSrv.URL + "/v1",
		"chat_model":         "chat-b",
		"vision":             false,
		"embedding_base_url": embedSrv.URL + "/v1",
		"embedding_model":    "embed-b",
		"summary_base_url":   summarySrv.URL + "/v1",
		"summary_model":      "summary-b",
		"chat_api_key":       chatPlain,
		"embedding_api_key":  embedPlain,
		"summary_api_key":    summaryPlain,
	})
	require.Equal(t, http.StatusOK, put.StatusCode, put.Body)
	assert.NotContains(t, put.Body, chatPlain)
	assert.NotContains(t, put.Body, embedPlain)
	assert.NotContains(t, put.Body, summaryPlain)
	require.NoError(t, json.Unmarshal([]byte(put.Body), &settings))
	assert.Equal(t, "chat-b", settings.ChatModel)
	assert.Equal(t, embedSrv.URL+"/v1", settings.EmbeddingBaseUrl)
	assert.Equal(t, "summary-b", settings.SummaryModel)
	assert.True(t, settings.ChatKeySet)
	assert.True(t, settings.EmbeddingKeySet)
	assert.True(t, settings.SummaryKeySet)

	again := request(t, app, http.MethodGet, "/api/inference", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, again.StatusCode, again.Body)
	assert.NotContains(t, again.Body, chatPlain)
	assert.NotContains(t, again.Body, embedPlain)
	assert.NotContains(t, again.Body, summaryPlain)
	assert.NotContains(t, again.Body, "chat_api_key")
	assert.NotContains(t, again.Body, "embedding_api_key")
	assert.NotContains(t, again.Body, "summary_api_key")

	models := request(t, app, http.MethodGet, "/api/inference/models", "Bearer "+key, nil)
	require.Equal(t, http.StatusOK, models.StatusCode, models.Body)

	var listed apitypes.InferenceModels
	require.NoError(t, json.Unmarshal([]byte(models.Body), &listed))
	assert.Equal(t, []string{"chat-a"}, listed.Chat)
	assert.Equal(t, []string{"embed-a"}, listed.Embedding)
	assert.Equal(t, []string{"summary-a"}, listed.Summary)

	independent := request(t, app, http.MethodPut, "/api/inference", "Bearer "+key, map[string]any{
		"chat_base_url":      chatSrv.URL + "/v1",
		"chat_model":         "chat-b",
		"vision":             false,
		"embedding_base_url": embedSrv.URL + "/v1",
		"embedding_model":    "embed-b",
		"summary_base_url":   summarySrv.URL + "/v1",
		"summary_model":      "summary-b",
	})
	require.Equal(t, http.StatusOK, independent.StatusCode, independent.Body)
}

func startAPIRuntime(t *testing.T, pool *pgxpool.Pool, chatURL, embedURL, summaryURL string) *inference.Runtime {
	t.Helper()

	secretStore, err := secrets.New(pool, hex.EncodeToString(bytes.Repeat([]byte{0x66}, crypto.KeySize)))
	require.NoError(t, err)

	store := inference.NewStore(pool, secretStore)
	require.NoError(t, store.Save(context.Background(), inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      chatURL,
			ChatModel:        "chat-a",
			Vision:           false,
			EmbeddingBaseURL: embedURL,
			EmbeddingModel:   "embed-a",
			SummaryBaseURL:   summaryURL,
			SummaryModel:     "summary-a",
		},
	}))
	runtime, err := inference.NewRuntime(context.Background(), store, inference.RuntimeConfig{
		Timeout:    2 * time.Second,
		Dimensions: 768,
	})
	require.NoError(t, err)

	return runtime
}

func inferenceModelsServer(t *testing.T, id string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data":   []map[string]any{{"id": id, "object": "model", "created": 1, "owned_by": "local"}},
		})
	}))
	t.Cleanup(srv.Close)

	return srv
}
