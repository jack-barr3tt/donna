package inference_test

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

	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestSettingsDefaultAndIndependentURLs(t *testing.T) {
	runtime, store, _ := startRuntime(t, "")

	got, err := runtime.Settings(context.Background())
	require.NoError(t, err)
	assert.Equal(t, store.Defaults().ChatBaseURL, got.ChatBaseURL)
	assert.Equal(t, store.Defaults().EmbeddingBaseURL, got.EmbeddingBaseURL)
	assert.Empty(t, got.ChatBaseURL)
	assert.Empty(t, got.EmbeddingBaseURL)
	assert.Empty(t, got.SummaryBaseURL)
	assert.Nil(t, runtime.Chat())
	assert.Nil(t, runtime.Embedding())
	assert.Nil(t, runtime.Summary())
	assert.False(t, got.ChatKeySet)
	assert.False(t, got.EmbeddingKeySet)
	assert.False(t, got.SummaryKeySet)

	chatSrv := modelsServer(t, "chat-model", "")
	embedSrv := modelsServer(t, "embed-model", "")
	summarySrv := modelsServer(t, "summary-model", "")
	updated, err := runtime.Update(context.Background(), inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      chatSrv.URL + "/v1",
			ChatModel:        "chat-model",
			Vision:           false,
			EmbeddingBaseURL: embedSrv.URL + "/v1",
			EmbeddingModel:   "embed-model",
			SummaryBaseURL:   summarySrv.URL + "/v1",
			SummaryModel:     "summary-model",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, chatSrv.URL+"/v1", updated.ChatBaseURL)
	assert.Equal(t, embedSrv.URL+"/v1", updated.EmbeddingBaseURL)
	assert.Equal(t, summarySrv.URL+"/v1", updated.SummaryBaseURL)
	assert.Equal(t, "chat-model", runtime.ChatModel())
	assert.Equal(t, "summary-model", runtime.SummaryModel())
	require.NoError(t, runtime.ProbeChat(context.Background()))
	require.NoError(t, runtime.ProbeEmbedding(context.Background()))
	require.NoError(t, runtime.ProbeSummary(context.Background()))

	chat, summary, embedding := runtime.Models(context.Background())
	assert.Equal(t, []string{"chat-model"}, chat)
	assert.Equal(t, []string{"summary-model"}, summary)
	assert.Equal(t, []string{"embed-model"}, embedding)
}

func TestUpdateCallsEmbeddingChangeHook(t *testing.T) {
	runtime, _, _ := startRuntime(t, "")
	called := 0

	runtime.SetOnEmbeddingChange(func(context.Context) error {
		called++
		return nil
	})

	_, err := runtime.Update(context.Background(), inference.Update{Settings: runtimeDefaults()})
	require.NoError(t, err)
	assert.Equal(t, 1, called)

	changed := runtimeDefaults()
	changed.ChatModel = "other-chat"
	_, err = runtime.Update(context.Background(), inference.Update{Settings: changed})
	require.NoError(t, err)
	assert.Equal(t, 1, called)

	changed.EmbeddingModel = "other-embed"
	_, err = runtime.Update(context.Background(), inference.Update{Settings: changed})
	require.NoError(t, err)
	assert.Equal(t, 2, called)
}

func TestStoredEndpointKeysAreEncrypted(t *testing.T) {
	runtime, _, pool := startRuntime(t, hex.EncodeToString(bytes.Repeat([]byte{0x55}, crypto.KeySize)))
	chatPlain := "chat-settings-key"
	embedPlain := "embed-settings-key"
	summaryPlain := "summary-settings-key"
	_, err := runtime.Update(context.Background(), inference.Update{
		Settings:        runtimeDefaults(),
		ChatAPIKey:      chatPlain,
		EmbeddingAPIKey: embedPlain,
		SummaryAPIKey:   summaryPlain,
	})
	require.NoError(t, err)

	got, err := runtime.Settings(context.Background())
	require.NoError(t, err)
	assert.True(t, got.ChatKeySet)
	assert.True(t, got.EmbeddingKeySet)
	assert.True(t, got.SummaryKeySet)

	var chatCipher, embedCipher, summaryCipher []byte
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT ciphertext FROM app_secrets WHERE name = 'chat_api_key'`).Scan(&chatCipher))
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT ciphertext FROM app_secrets WHERE name = 'embedding_api_key'`).Scan(&embedCipher))
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT ciphertext FROM app_secrets WHERE name = 'summary_api_key'`).Scan(&summaryCipher))
	assert.False(t, bytes.Contains(chatCipher, []byte(chatPlain)))
	assert.False(t, bytes.Contains(embedCipher, []byte(embedPlain)))
	assert.False(t, bytes.Contains(summaryCipher, []byte(summaryPlain)))
}

func TestEndpointKeysAreIndependent(t *testing.T) {
	chatSrv := modelsServer(t, "chat-model", "chat-key")
	embedSrv := modelsServer(t, "embed-model", "embed-key")
	summarySrv := modelsServer(t, "summary-model", "summary-key")
	runtime, _, _ := startRuntime(t, hex.EncodeToString(bytes.Repeat([]byte{0x55}, crypto.KeySize)))
	_, err := runtime.Update(context.Background(), inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      chatSrv.URL + "/v1",
			ChatModel:        "chat-model",
			Vision:           false,
			EmbeddingBaseURL: embedSrv.URL + "/v1",
			EmbeddingModel:   "embed-model",
			SummaryBaseURL:   summarySrv.URL + "/v1",
			SummaryModel:     "summary-model",
		},
		ChatAPIKey:      "chat-key",
		EmbeddingAPIKey: "embed-key",
		SummaryAPIKey:   "summary-key",
	})
	require.NoError(t, err)
	require.NoError(t, runtime.ProbeChat(context.Background()))
	require.NoError(t, runtime.ProbeEmbedding(context.Background()))
	require.NoError(t, runtime.ProbeSummary(context.Background()))
}

func TestVisionForcedOffWhenModelRejectsImages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"text-only","object":"model","created":1,"owned_by":"local"}]}`))
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"image input is not supported","type":"invalid_request_error"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	runtime, _, _ := startRuntime(t, "")
	got, err := runtime.Update(context.Background(), inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      srv.URL + "/v1",
			ChatModel:        "text-only",
			Vision:           true,
			EmbeddingBaseURL: srv.URL + "/v1",
			EmbeddingModel:   "embed",
			SummaryBaseURL:   srv.URL + "/v1",
			SummaryModel:     "text-only",
		},
	})
	require.NoError(t, err)
	assert.False(t, got.Vision)
}

func TestOpenAIMissingKeyIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, `{"error":{"message":"missing key","type":"invalid_request_error"}}`, http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
	}))
	t.Cleanup(srv.Close)

	// Point the stored URL at a host named like OpenAI by using the test server
	// with a rejected key. The runtime treats 401 as unavailable.
	runtime, _, _ := startRuntime(t, "")
	_, err := runtime.Update(context.Background(), inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      srv.URL + "/v1",
			ChatModel:        "gpt-test",
			Vision:           false,
			EmbeddingBaseURL: srv.URL + "/v1",
			EmbeddingModel:   "embed",
			SummaryBaseURL:   srv.URL + "/v1",
			SummaryModel:     "gpt-test",
		},
	})
	require.NoError(t, err)
	require.ErrorIs(t, runtime.ProbeChat(context.Background()), inference.ErrUnavailable)
}

func startRuntime(t *testing.T, encryptionKey string) (*inference.Runtime, *inference.Store, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.Open(t)
	secretStore, err := secrets.New(pool, encryptionKey)
	require.NoError(t, err)

	store := inference.NewStore(pool, secretStore)
	runtime, err := inference.NewRuntime(context.Background(), store, inference.RuntimeConfig{
		Timeout:    time.Second,
		Dimensions: 768,
	})
	require.NoError(t, err)

	return runtime, store, pool
}

func runtimeDefaults() inference.Settings {
	return inference.Settings{
		ChatBaseURL:      "http://chat.example/v1",
		ChatModel:        "chat-model",
		Vision:           false,
		EmbeddingBaseURL: "http://embed.example/v1",
		EmbeddingModel:   "embed-model",
		SummaryBaseURL:   "http://summary.example/v1",
		SummaryModel:     "summary-model",
	}
}

func modelsServer(t *testing.T, id, key string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}

		if key != "" && r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, `{"error":{"message":"bad key"}}`, http.StatusUnauthorized)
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

func TestListModelsReadsIDs(t *testing.T) {
	srv := modelsServer(t, "listed", "")
	got, err := inference.ListModels(context.Background(), srv.URL+"/v1", "")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "listed", got[0].ID)
}
