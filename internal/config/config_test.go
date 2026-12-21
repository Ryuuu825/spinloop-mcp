package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	key, value, ok := parseLine(`export SPINLOOP_MODEL="deepseek-v4.1-flash"`)
	if !ok || key != "SPINLOOP_MODEL" || value != "deepseek-v4.1-flash" {
		t.Fatalf("got %q %q %v", key, value, ok)
	}
}

func TestLoadFileAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("SPINLOOP_MODEL=from-file\nSPINLOOP_PORT=9001\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPINLOOP_ENV", path)
	t.Setenv("SPINLOOP_MODEL", "from-env")
	t.Setenv("SPINLOOP_EXPLAIN_MODEL", "")
	t.Setenv("SPINLOOP_REVISE_MODEL", "")
	store := Load()
	got := store.Get()
	if got.Model != "from-env" || got.ExplainModel != "from-env" || got.ReviseModel != "from-env" {
		t.Fatalf("model %+v", got)
	}
	if got.Port != 9001 {
		t.Fatalf("port %d", got.Port)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := &Store{path: filepath.Join(dir, ".env"), vals: Values{APIKey: "secret-key", Timeout: 120 * time.Second, Port: 7432}}
	err := store.Save(Values{
		BaseURL: "https://example.test/v1",
		APIKey:  "",
		Model:   "demo",
		Timeout: 90 * time.Second,
		Port:    7500,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if store.Get().APIKey != "secret-key" {
		t.Fatalf("blank key should keep previous secret")
	}
	if store.Get().Model != "demo" || store.Get().ExplainModel != "demo" || store.Get().ReviseModel != "demo" || store.Get().Port != 7500 {
		t.Fatalf("%+v", store.Get())
	}
	if len(raw) == 0 {
		t.Fatal("empty file")
	}
}

func TestSplitExplainAndReviseModels(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("SPINLOOP_MODEL=shared\nSPINLOOP_EXPLAIN_MODEL=claude-haiku-5-5\nSPINLOOP_REVISE_MODEL=deepseek-v4.1-flash\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPINLOOP_ENV", path)
	t.Setenv("SPINLOOP_MODEL", "")
	t.Setenv("SPINLOOP_EXPLAIN_MODEL", "")
	t.Setenv("SPINLOOP_REVISE_MODEL", "")
	got := Load().Get()
	if got.ExplainModel != "claude-haiku-5-5" || got.ReviseModel != "deepseek-v4.1-flash" || got.Model != "claude-haiku-5-5" {
		t.Fatalf("%+v", got)
	}
	if got.EmbedModel != "qwen3-embedding-8b" {
		t.Fatalf("embed model %q", got.EmbedModel)
	}
}
