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
	if !strings.Contains(text, `id="job-status"`) {
		t.Fatal("missing article status mount")
	}
	if !strings.Contains(text, `status.json`) {
		t.Fatal("article should poll status.json")
	}
}

func TestDoneStatusVisibleOnCatalog(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	if err := archive.SetStatus(workspace, Status{
		State:   "done",
		Title:   "Job done notification",
		Message: "The coding agent finished.",
	}); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(Dir(workspace), "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, "Primary agent finished") {
		t.Fatalf("missing done banner: %s", text)
	}
	if !strings.Contains(text, "Job done notification") {
		t.Fatalf("missing job title: %s", text)
	}
	if strings.Contains(text, "is done") {
		t.Fatalf("banner still says the feature is done: %s", text)
	}
	if strings.Contains(text, "location.reload") || strings.Contains(text, `http-equiv="refresh"`) {
		t.Fatal("catalog should update status without a full page reload")
	}
	if !strings.Contains(text, `fetch("/manifest.json"`) {
		t.Fatal("catalog should poll manifest.json")
	}
}

func TestInjectArticleStatus(t *testing.T) {
	old := []byte(`<!DOCTYPE html><html><body><main class="container"><h1>Old note</h1></main></body></html>`)
	got := string(InjectArticleStatus(old))
	if !strings.Contains(got, `id="job-status"`) {
		t.Fatalf("missing injected status mount: %s", got)
	}
	if !strings.Contains(got, `status.json`) {
		t.Fatalf("missing injected status poller: %s", got)
	}
	again := string(InjectArticleStatus([]byte(got)))
	if strings.Count(again, `id="job-status"`) != 1 {
		t.Fatalf("injected twice: %s", again)
	}
	stale := []byte(`<html><body><main class="container"><div id="job-status"></div></main><script>function renderJobStatus(){ strong.textContent = (status.title || "Job") + " is done"; }</script></body></html>`)
	refreshed := string(InjectArticleStatus(stale))
	if strings.Contains(refreshed, `" is done"`) {
		t.Fatalf("stale done banner script remained: %s", refreshed)
	}
	if !strings.Contains(refreshed, "Primary agent finished") {
		t.Fatalf("current done banner script missing: %s", refreshed)
	}
}

func TestWriteKeepsDoneStatus(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	if err := archive.SetStatus(workspace, Status{State: "done", Title: "Keep me"}); err != nil {
		t.Fatal(err)
	}
	html, err := RenderArticle("Token refresh", "sample summary", `<p>Short note.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Token refresh", "sample summary", html); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"state": "done"`) {
		t.Fatalf("done status was cleared: %s", raw)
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
