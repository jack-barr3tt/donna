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

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/crypto"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/secrets"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestRuntimeRecordsChatAndEmbeddingUsage(t *testing.T) {
	pool := testdb.Open(t)
	secretStore, err := secrets.New(pool, hex.EncodeToString(bytes.Repeat([]byte{0x66}, crypto.KeySize)))
	require.NoError(t, err)

	chatSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-test","object":"chat.completion","created":1,"model":"chat-a",
			"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"{\"ok\":true}"}}],
			"usage":{"prompt_tokens":11,"completion_tokens":3,"total_tokens":14,"prompt_tokens_details":{"cached_tokens":2},"completion_tokens_details":{"reasoning_tokens":1}}
		}`))
	}))
	t.Cleanup(chatSrv.Close)

	embedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))

			return
		}

		vec := make([]float64, 768)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"model":  "embed-a",
			"data":   []map[string]any{{"object": "embedding", "index": 0, "embedding": vec}},
			"usage":  map[string]int{"prompt_tokens": 5, "total_tokens": 5},
		})
	}))
	t.Cleanup(embedSrv.Close)

	settings := inference.NewStore(pool, secretStore)
	require.NoError(t, settings.Save(context.Background(), inference.Update{
		Settings: inference.Settings{
			ChatBaseURL:      chatSrv.URL + "/v1",
			ChatModel:        "chat-a",
			EmbeddingBaseURL: embedSrv.URL + "/v1",
			EmbeddingModel:   "embed-a",
			SummaryBaseURL:   chatSrv.URL + "/v1",
			SummaryModel:     "chat-a",
		},
	}))

	runtime, err := inference.NewRuntime(context.Background(), settings, inference.RuntimeConfig{
		Timeout:    2 * time.Second,
		Dimensions: 768,
	})
	require.NoError(t, err)
	runtime.SetRecorder(inference.NewStoreRecorder(store.New(pool)))

	threadID := uuid.New()
	_, _, usage, err := runtime.Chat().Plan(inference.WithCall(context.Background(), inference.PurposeAgentTurn, threadID, uuid.Nil), []inference.Message{
		{Role: "user", Text: "hello"},
	}, map[string]any{"type": "object"})
	require.NoError(t, err)
	assert.Equal(t, 14, usage.TotalTokens)
	assert.Equal(t, 2, usage.CachedTokens)
	assert.Equal(t, 1, usage.ReasoningTokens)

	_, embedUsage, err := runtime.Embedding().Embed(inference.WithCall(context.Background(), inference.PurposeMemoryQueryEmbed, uuid.Nil, uuid.Nil), []string{"hello"}, inference.KindQuery)
	require.NoError(t, err)
	assert.Equal(t, 5, embedUsage.TotalTokens)

	from := time.Now().UTC().Add(-time.Hour)
	to := time.Now().UTC().Add(time.Hour)
	st := store.New(pool)

	totals, err := st.InferenceUsageTotals(context.Background(), from, to)
	require.NoError(t, err)
	assert.Equal(t, 2, totals.Calls)
	assert.Equal(t, 19, totals.TotalTokens)
	assert.Equal(t, 2, totals.CachedTokens)
	assert.Equal(t, 1, totals.ReasoningTokens)

	recent, err := st.ListRecentInferenceCalls(context.Background(), from, to, 50, nil)
	require.NoError(t, err)
	require.Len(t, recent, 2)

	purposes := []string{recent[0].Purpose, recent[1].Purpose}
	assert.ElementsMatch(t, []string{inference.PurposeAgentTurn, inference.PurposeMemoryQueryEmbed}, purposes)
}
