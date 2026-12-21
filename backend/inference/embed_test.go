package inference_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/config"
	"github.com/jack-barr3tt/donna/backend/inference"
)

func TestLocalEmbeddingPrefixes(t *testing.T) {
	var inputs [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
			return
		}
		if r.URL.Path != "/v1/embeddings" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read: %v", err)
		}
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("decode: %v", err)
		}
		if _, ok := req["dimensions"]; ok {
			t.Errorf("embeddinggemma should not send dimensions: %#v", req["dimensions"])
		}
		raw, _ := req["input"].([]any)
		got := make([]string, len(raw))
		for i, v := range raw {
			got[i], _ = v.(string)
		}
		inputs = append(inputs, got)
		writeEmbeddingResponse(w, len(got), 4)
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewEmbedding(config.Embedding{
		BaseURL:    srv.URL + "/v1",
		Model:      "embeddinggemma-300m",
		Dimensions: 4,
	}, "")
	require.NoError(t, err)

	vecs, err := client.Embed(context.Background(), []string{"dentist"}, inference.KindQuery)
	require.NoError(t, err)
	require.Len(t, vecs, 1)
	assert.Len(t, vecs[0], 4)
	_, err = client.Embed(context.Background(), []string{"book a visit"}, inference.KindDocument)
	require.NoError(t, err)
	require.Len(t, inputs, 2)
	assert.Equal(t, "task: search result | query: dentist", inputs[0][0])
	assert.Equal(t, "title: none | text: book a visit", inputs[1][0])
	require.NoError(t, client.Probe(context.Background()))
}

func TestOpenAIEmbeddingsDimensionsAndNoPrefixes(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if strings.HasSuffix(r.URL.Path, "/models") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/embeddings") {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode: %v", err)
		}
		writeEmbeddingResponse(w, 1, 4)
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewEmbedding(config.Embedding{
		BaseURL:    srv.URL + "/v1",
		Model:      "text-embedding-3-small",
		Dimensions: 4,
	}, "test-openai-key")
	require.NoError(t, err)

	_, err = client.Embed(context.Background(), []string{"dentist"}, inference.KindQuery)
	require.NoError(t, err)
	assert.Equal(t, "Bearer test-openai-key", auth)
	dims, ok := got["dimensions"].(float64)
	require.True(t, ok)
	assert.Equal(t, 4, int(dims))
	input, _ := got["input"].([]any)
	require.Len(t, input, 1)
	assert.Equal(t, "dentist", input[0])
}

func TestHTTPEmbeddingSendsAPIKey(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[]}`))
			return
		}
		if r.URL.Path != "/v1/embeddings" {
			http.NotFound(w, r)
			return
		}
		writeEmbeddingResponse(w, 1, 4)
	}))
	t.Cleanup(srv.Close)

	client, err := inference.NewEmbedding(config.Embedding{
		BaseURL:    srv.URL + "/v1",
		Model:      "embeddinggemma-300m",
		Dimensions: 4,
	}, "local-server-key")
	require.NoError(t, err)
	_, err = client.Embed(context.Background(), []string{"dentist"}, inference.KindQuery)
	require.NoError(t, err)
	assert.Equal(t, "Bearer local-server-key", auth)
}

func TestFakeEmbeddingDeterministic(t *testing.T) {
	f := &inference.FakeEmbedding{Dimensions: 8}
	a, err := f.Embed(context.Background(), []string{"same"}, inference.KindQuery)
	require.NoError(t, err)
	b, err := f.Embed(context.Background(), []string{"same"}, inference.KindQuery)
	require.NoError(t, err)
	require.Len(t, a, 1)
	assert.Len(t, a[0], 8)
	assert.Equal(t, a[0], b[0])
}

func writeEmbeddingResponse(w http.ResponseWriter, n, dims int) {
	data := make([]map[string]any, n)
	for i := 0; i < n; i++ {
		vec := make([]float64, dims)
		for j := range vec {
			vec[j] = float64(i+j) / 10
		}
		data[i] = map[string]any{
			"object":    "embedding",
			"index":     i,
			"embedding": vec,
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   data,
		"model":  "test",
		"usage":  map[string]int{"prompt_tokens": 1, "total_tokens": 1},
	})
}
