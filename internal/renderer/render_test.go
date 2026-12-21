package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderArticle(t *testing.T) {
	html, err := RenderArticle("Token refresh", "Rotate the refresh token.", `<h2>What this change is</h2><p>Refresh happens on the server.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, "<!DOCTYPE html>") {
		t.Fatal("missing doctype")
	}
	if !strings.Contains(text, "Token refresh") {
		t.Fatal("missing title")
	}
	if !strings.Contains(text, "Refresh happens on the server.") {
		t.Fatal("missing body")
	}
	if !strings.Contains(text, "Pico CSS") {
		t.Fatal("missing embedded Pico CSS")
	}
}

func TestRefreshEmbeddedCSS(t *testing.T) {
	old := []byte(`<html><head><style>old-css</style></head><body>note</body></html>`)
	got := string(RefreshEmbeddedCSS(old, "new-css"))
	if !strings.Contains(got, "<style>new-css</style>") {
		t.Fatalf("css not refreshed: %s", got)
	}
	if strings.Contains(got, "old-css") {
		t.Fatalf("old css remained: %s", got)
	}
}

func TestSanitizeStripsScript(t *testing.T) {
	got, err := SanitizeFragment(`<h2>Safe</h2><script>alert(1)</script><p onclick="x()">Hello</p>`)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if strings.Contains(text, "script") || strings.Contains(text, "onclick") || strings.Contains(text, "alert") {
		t.Fatalf("unsafe html survived: %s", text)
	}
	if !strings.Contains(text, "Hello") {
		t.Fatalf("lost text: %s", text)
	}
}

func TestNormalizeFullDocument(t *testing.T) {
	got := NormalizeFragment("```html\n<!DOCTYPE html><html><body><p>Hi</p></body></html>\n```")
	if got != "<p>Hi</p>" {
		t.Fatalf("got %q", got)
	}
}

func TestArchiveDelete(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	html, err := RenderArticle("Token refresh", "sample summary", `<p>Refresh the session cookie.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	article, err := archive.WriteToy(workspace, "article", "Token refresh", "sample summary", html)
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.DeleteFromDir(Dir(workspace), article.Filename); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(Dir(workspace), article.Filename)); !os.IsNotExist(err) {
		t.Fatalf("article file still present: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), article.Filename) {
		t.Fatalf("manifest still lists %s: %s", article.Filename, raw)
	}
	if err := archive.DeleteFromDir(Dir(workspace), "../index.html"); err == nil {
		t.Fatal("expected path traversal to fail")
	}
	if err := archive.DeleteFromDir(Dir(workspace), "index.html"); err == nil {
		t.Fatal("expected index.html delete to fail")
	}
}

func TestArchiveWrite(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	html, err := RenderArticle("Token refresh", "sample summary", `<p>Refresh the session cookie.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	article, err := archive.WriteToy(workspace, "article", "Token refresh", "sample summary", html)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(Dir(workspace), article.Filename)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(Dir(workspace), "index.html")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), article.Filename) != 1 {
		t.Fatalf("manifest duplicated %s: %s", article.Filename, raw)
	}
}

func TestReadContextFilesRejectsEscape(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "ok.go"), []byte("package demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := ReadContextFiles(workspace, []string{"../secret.txt", "ok.go", ".env"})
	if !strings.Contains(got, "package demo") {
		t.Fatalf("missing allowed file: %s", got)
	}
	if strings.Contains(got, "secret") {
		t.Fatalf("escaped path was read: %s", got)
	}
}

func TestEmptyManifestIsArray(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	if err := archive.EnsureCatalog(workspace); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("manifest %q", raw)
	}
}

func TestStatusVisibleOnCatalog(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	if err := archive.SetStatus(workspace, Status{
		State: "error",
		Title: "Tool call test",
		Error: "missing x-opencode-session",
	}); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(Dir(workspace), "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, "Could not generate Tool call test") {
		t.Fatalf("missing error banner: %s", text)
	}
	if !strings.Contains(text, "missing x-opencode-session") {
		t.Fatalf("missing error text: %s", text)
	}
}
