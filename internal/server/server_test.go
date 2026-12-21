package server

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/renderer"
)

func TestServesCatalog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>catalog</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(nil)
	s.SetRoot(dir)
	if err := s.Start(17432); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "<html>catalog</html>" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestDeleteArticle(t *testing.T) {
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Token refresh", "sample summary", `<p>Keep this note.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	article, err := archive.WriteToy(workspace, "article", "Token refresh", "sample summary", html)
	if err != nil {
		t.Fatal(err)
	}

	s := New(nil)
	s.SetArchive(archive)
	s.SetRoot(renderer.Dir(workspace))
	if err := s.Start(17532); err != nil {
		t.Fatal(err)
	}

	resp, err := http.PostForm(s.URL()+"/delete", url.Values{"filename": {article.Filename}})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(workspace), article.Filename)); !os.IsNotExist(err) {
		t.Fatalf("article still present: %v", err)
	}

	bad, err := http.PostForm(s.URL()+"/delete", url.Values{"filename": {"../index.html"}})
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for traversal, got %d", bad.StatusCode)
	}
}

func TestSettingsPageLayout(t *testing.T) {
	s := New(nil)
	if err := s.Start(17932); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL() + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without a config store, got %d", resp.StatusCode)
	}

	store := &structStore{path: "/tmp/spinloop-settings-test.env"}
	s = New(store)
	if err := s.Start(17942); err != nil {
		t.Fatal(err)
	}
	resp, err = http.Get(s.URL() + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	for _, want := range []string{
		`class="settings-form"`,
		`class="settings-card"`,
		`Cloudflare Access`,
		`class="settings-actions"`,
		`name="base_url"`,
		`name="api_key"`,
		`name="cf_secret"`,
		`Leave blank to keep the saved key`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("settings page missing %q", want)
		}
	}
	if strings.Contains(text, `placeholder="••••`) {
		t.Fatal("secret suffix is still shown in the placeholder")
	}
}

type structStore struct {
	path string
}

func (s *structStore) Get() config.Values {
	return config.Values{
		BaseURL: "http://example.test/v1",
		APIKey:  "secret-key-value",
		Model:   "test-model",
		Timeout: 120 * time.Second,
		Port:    7432,
	}
}

func (s *structStore) Path() string { return s.path }

func (s *structStore) Save(config.Values) error { return nil }

func TestStartFallsBackWhenPortBusy(t *testing.T) {
	holder, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	_, portStr, err := net.SplitHostPort(holder.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	s := New(nil)
	if err := s.Start(port); err != nil {
		t.Fatal(err)
	}
	if s.URL() == "" || strings.HasSuffix(s.URL(), ":"+portStr) {
		t.Fatalf("expected fallback port, got %s", s.URL())
	}
}
