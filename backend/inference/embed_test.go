package inference

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jack-barr3tt/donna/backend/config"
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

	client, err := NewEmbedding(config.Embedding{
		BaseURL:    srv.URL + "/v1",
		Model:      "embeddinggemma-300m",
		Dimensions: 4,
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	vecs, err := client.Embed(context.Background(), []string{"dentist"}, KindQuery)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 1 || len(vecs[0]) != 4 {
		t.Fatalf("vectors = %#v", vecs)
	}
	if _, err := client.Embed(context.Background(), []string{"book a visit"}, KindDocument); err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 2 {
		t.Fatalf("calls = %d", len(inputs))
	}
	if inputs[0][0] != "task: search result | query: dentist" {
		t.Fatalf("query input = %q", inputs[0][0])
	}
	if inputs[1][0] != "title: none | text: book a visit" {
		t.Fatalf("document input = %q", inputs[1][0])
	}
	if err := client.Probe(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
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

	client, err := NewEmbedding(config.Embedding{
		BaseURL:    srv.URL + "/v1",
		Model:      "text-embedding-3-small",
		Dimensions: 4,
	}, "test-openai-key")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Embed(context.Background(), []string{"dentist"}, KindQuery); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer test-openai-key" {
		t.Fatalf("Authorization = %q", auth)
	}
	if got["dimensions"] != float64(4) {
		t.Fatalf("dimensions = %#v", got["dimensions"])
	}
	input, _ := got["input"].([]any)
	if len(input) != 1 || input[0] != "dentist" {
		t.Fatalf("input = %#v", got["input"])
	}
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

	client, err := NewEmbedding(config.Embedding{
		BaseURL:    srv.URL + "/v1",
		Model:      "embeddinggemma-300m",
		Dimensions: 4,
	}, "local-server-key")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Embed(context.Background(), []string{"dentist"}, KindQuery); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer local-server-key" {
		t.Fatalf("Authorization = %q", auth)
	}
}

func TestFakeEmbeddingDeterministic(t *testing.T) {
	f := &FakeEmbedding{Dimensions: 8}
	a, err := f.Embed(context.Background(), []string{"same"}, KindQuery)
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.Embed(context.Background(), []string{"same"}, KindQuery)
	if err != nil {
		t.Fatal(err)
	}
	if len(a[0]) != 8 {
		t.Fatalf("dims = %d", len(a[0]))
	}
	for i := range a[0] {
		if a[0][i] != b[0][i] {
			t.Fatalf("vectors differ at %d", i)
		}
	}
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
