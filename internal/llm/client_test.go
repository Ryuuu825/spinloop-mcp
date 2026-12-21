package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"spinloop-mcp/internal/config"
)

func TestCompleteText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `<p>Hello</p>`}},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("SPINLOOP_BASE_URL", srv.URL)
	t.Setenv("SPINLOOP_API_KEY", "test-key")
	t.Setenv("SPINLOOP_MODEL", "demo")
	t.Setenv("SPINLOOP_EXPLAIN_MODEL", "")
	t.Setenv("SPINLOOP_REVISE_MODEL", "")

	client := New(config.Load())
	got, err := client.CompleteText(context.Background(), "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	if got != `<p>Hello</p>` {
		t.Fatalf("got %q", got)
	}
}

func TestSplitModelsAndHaikuTemperature(t *testing.T) {
	var models []string
	var temps []bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
		}
		models = append(models, fmt.Sprint(payload["model"]))
		_, hasTemp := payload["temperature"]
		temps = append(temps, hasTemp)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `ok`}},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("SPINLOOP_BASE_URL", srv.URL)
	t.Setenv("SPINLOOP_API_KEY", "test-key")
	t.Setenv("SPINLOOP_MODEL", "shared")
	t.Setenv("SPINLOOP_EXPLAIN_MODEL", "claude-haiku-5-5")
	t.Setenv("SPINLOOP_REVISE_MODEL", "deepseek-v4.1-flash")

	client := New(config.Load())
	if _, err := client.CompleteText(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CompleteRevise(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0] != "claude-haiku-5-5" || models[1] != "deepseek-v4.1-flash" {
		t.Fatalf("models %#v", models)
	}
	if len(temps) != 2 || temps[0] || !temps[1] {
		t.Fatalf("temperature flags %#v", temps)
	}
}

func TestUserAgentWithoutOpenCodeSession(t *testing.T) {
	var gotSession, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSession = r.Header.Get("x-opencode-session")
		gotUA = r.Header.Get("User-Agent")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"title":"ok"}`}},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("SPINLOOP_BASE_URL", srv.URL)
	t.Setenv("SPINLOOP_API_KEY", "test-key")
	t.Setenv("SPINLOOP_MODEL", "demo")
	t.Setenv("SPINLOOP_EXPLAIN_MODEL", "")
	t.Setenv("SPINLOOP_REVISE_MODEL", "")

	client := New(config.Load())
	if _, err := client.CompleteJSON(context.Background(), "sys", "user", "toy", map[string]any{"type": "object"}); err != nil {
		t.Fatal(err)
	}
	if gotUA != userAgent {
		t.Fatalf("user agent %q", gotUA)
	}
	if gotSession != "" {
		t.Fatalf("non-OpenCode host should omit session, got %q", gotSession)
	}
}

func TestOpenCodeSessionHeader(t *testing.T) {
	var sessions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sessions = append(sessions, r.Header.Get("x-opencode-session"))
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"title":"ok"}`}},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("SPINLOOP_BASE_URL", "https://opencode.ai/inference/go/openai/v1")
	t.Setenv("SPINLOOP_API_KEY", "test-key")
	t.Setenv("SPINLOOP_MODEL", "demo")
	t.Setenv("SPINLOOP_EXPLAIN_MODEL", "")
	t.Setenv("SPINLOOP_REVISE_MODEL", "")

	client := New(config.Load())
	client.httpClient.Transport = rewriteHost{base: srv.URL}

	if _, err := client.CompleteJSON(context.Background(), "sys", "user", "toy", map[string]any{"type": "object"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CompleteJSON(context.Background(), "sys", "user", "toy", map[string]any{"type": "object"}); err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 || sessions[0] == "" || sessions[0] != sessions[1] {
		t.Fatalf("sessions %#v", sessions)
	}
}

func TestMissingSessionIsNotRetryable(t *testing.T) {
	err := fmt.Errorf(`llm http 400: {"type":"error","error":{"type":"MissingSessionID","message":"Request is missing x-opencode-session"}}`)
	if retryable(err) {
		t.Fatal("missing session should fail immediately")
	}
	if !retryable(fmt.Errorf("llm http 400: response_format json_schema is not supported")) {
		t.Fatal("unsupported schema should still retry")
	}
}

func TestIsOpenCode(t *testing.T) {
	if !isOpenCode("https://opencode.ai/inference/go/openai/v1") {
		t.Fatal("expected opencode host")
	}
	if isOpenCode("http://localhost:11434/v1") {
		t.Fatal("local host should not look like OpenCode")
	}
}

type rewriteHost struct {
	base string
}

func (r rewriteHost) RoundTrip(req *http.Request) (*http.Response, error) {
	target := strings.TrimRight(r.base, "/") + req.URL.Path
	parsed, err := http.NewRequestWithContext(req.Context(), req.Method, target, req.Body)
	if err != nil {
		return nil, err
	}
	parsed.Header = req.Header.Clone()
	return http.DefaultTransport.RoundTrip(parsed)
}
