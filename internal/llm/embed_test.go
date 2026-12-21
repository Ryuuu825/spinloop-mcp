package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"spinloop-mcp/internal/config"
)

func TestEmbedUsesQwenEmbeddingModel(t *testing.T) {
	var gotPath, gotModel, gotSession string
	var gotInput []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotSession = r.Header.Get("x-opencode-session")
		var payload embedRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
		}
		gotModel = payload.Model
		gotInput = payload.Input
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 1, "embedding": []float32{0, 1}},
				{"index": 0, "embedding": []float32{1, 0}},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("SPINLOOP_BASE_URL", srv.URL)
	t.Setenv("SPINLOOP_API_KEY", "test-key")
	t.Setenv("SPINLOOP_EMBED_MODEL", "")
	client := New(config.Load())
	got, err := client.Embed(context.Background(), []string{"redirect", "revise"})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/embeddings" {
		t.Fatalf("path %q", gotPath)
	}
	if gotModel != "qwen3-embedding-8b" {
		t.Fatalf("model %q", gotModel)
	}
	if gotSession != "" {
		t.Fatal("embedding requests should omit x-opencode-session")
	}
	if len(gotInput) != 2 || gotInput[0] != "redirect" {
		t.Fatalf("input %#v", gotInput)
	}
	if len(got) != 2 || got[0][0] != 1 || got[1][1] != 1 {
		t.Fatalf("vectors %#v", got)
	}
}
