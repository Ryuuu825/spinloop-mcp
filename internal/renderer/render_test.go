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
	if !strings.Contains(text, "renderRecap") {
		t.Fatal("article should render a done recap")
	}
	if !strings.Contains(text, `id="prompt-revise"`) {
		t.Fatal("missing revise panel")
	}
	if strings.Contains(text, `id="prompt-good"`) {
		t.Fatal("article still has a Good toggle")
	}
	if !strings.Contains(text, `id="prompt-bad"`) {
		t.Fatal("missing Bad revise button")
	}
	if strings.Contains(text, `id="prompt-save"`) {
		t.Fatal("article still has a Save button")
	}
	if !strings.Contains(text, "box.value = revised") {
		t.Fatal("article revise should fill the textarea with the revised text")
	}
	if strings.Contains(text, `box.value = ""`) {
		t.Fatal("article revise still clears the textarea")
	}
}

func TestNoteFragmentRendersSections(t *testing.T) {
	raw := "```json\n" + `{
	  "what": "加一個 redirect，令舊路徑仲開到。",
	  "mermaid": "flowchart TD\n  A[收到請求] --> B{係舊路徑?}\n  B -->|係| C[301 轉去新路徑]\n  B -->|唔係| D[正常處理]",
	  "why": ["直接刪舊檔會搞到舊書籤 404。", "之後睇 log 先決定清唔清。"],
	  "warnings": [{"title": "舊連結 404", "risk": "即刻刪舊 handler 會失效。", "safe": "留住 301 redirect。"}]
	}` + "\n```"
	fragment, err := NoteFragment(raw)
	if err != nil {
		t.Fatal(err)
	}
	html, err := RenderArticle("Redirect", "Keep the old path.", fragment)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	intro := strings.Index(text, "<h2>在做什麼</h2>")
	flow := strings.Index(text, "<h2>怎麼走</h2>")
	explain := strings.Index(text, "<h2>解釋</h2>")
	watch := strings.Index(text, "<h2>注意</h2>")
	if intro < 0 || flow < intro || explain < flow || watch < explain {
		t.Fatalf("rendered order intro=%d flow=%d explain=%d watch=%d", intro, flow, explain, watch)
	}
	if !strings.Contains(text, "加一個 redirect") || !strings.Contains(text, "flowchart TD") || !strings.Contains(text, "舊連結 404") {
		t.Fatal("waiting note fields were dropped")
	}
	if strings.Contains(text, "click ") || strings.Contains(text, "```") {
		t.Fatal("mermaid fence or click leaked into the page")
	}
}

func TestLongerExplanationSurvives(t *testing.T) {
	fragment := `<h2>在做什麼</h2><p>分開解釋同修訂。</p><h2>怎麼走</h2><pre class="mermaid">flowchart TD
A[開始] --> B[寫筆記]</pre><h2>解釋</h2><p>開頭一句就夠掃一眼。</p><p>解釋先講點解，再講工程師要知嘅影響。</p><h2>注意</h2><ul class="watch-list"><li><strong>舊稿</strong><p>舊稿冇解釋段。</p><p>新稿先加，舊稿唔使重寫。</p></li></ul>`
	html, err := RenderArticle("Short intro", "Add a longer explanation.", fragment)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	intro := strings.Index(text, "<h2>在做什麼</h2>")
	flow := strings.Index(text, "<h2>怎麼走</h2>")
	explain := strings.Index(text, "<h2>解釋</h2>")
	watch := strings.Index(text, "<h2>注意</h2>")
	if intro < 0 || flow < intro || explain < flow || watch < explain {
		t.Fatalf("rendered order intro=%d flow=%d explain=%d watch=%d", intro, flow, explain, watch)
	}
	if !strings.Contains(text, "開頭一句就夠掃一眼。") || !strings.Contains(text, "再講工程師要知嘅影響。") {
		t.Fatal("longer explanation was stripped")
	}
}

func TestGraphifyWalkthrough(t *testing.T) {
	got := GraphifyWalkthrough(`<h2>怎麼走</h2><ol><li>讀 cookie</li><li>過期就刷新</li><li>寫回 session</li></ol>`)
	if !strings.Contains(got, `class="mermaid"`) || !strings.Contains(got, "flowchart TD") {
		t.Fatalf("missing flowchart: %s", got)
	}
	if strings.Contains(got, "<ol>") || !strings.Contains(got, "讀 cookie") {
		t.Fatalf("steps not converted: %s", got)
	}
	kept := GraphifyWalkthrough(`<h2>怎麼走</h2><pre class="mermaid">flowchart TD
  A[開始] --&gt; B[結束]</pre>`)
	if strings.Count(kept, `class="mermaid"`) != 1 {
		t.Fatalf("existing mermaid was rewritten: %s", kept)
	}
}

func TestWatchifyNotes(t *testing.T) {
	got := WatchifyNotes(`<h2>注意</h2><ul><li>舊檔唔好即刻刪，留返 redirect</li><li>id 要唯一</li></ul>`)
	if !strings.Contains(got, `class="watch-list"`) || !strings.Contains(got, `class="watch-card"`) {
		t.Fatalf("plain notes not converted: %s", got)
	}
	if strings.Contains(got, "<ul><li>") || !strings.Contains(got, "舊檔唔好即刻刪") {
		t.Fatalf("watch text missing: %s", got)
	}
	structured := WatchifyNotes(`<h2>注意</h2><ul class="watch-list"><li><strong>舊連結</strong><p>即刻刪舊檔，舊書籤會 404。</p><p>留 redirect，舊路徑仲開到。</p></li></ul>`)
	if !strings.Contains(structured, `class="watch-bad"`) || !strings.Contains(structured, `class="watch-good"`) {
		t.Fatalf("structured cards missing trap lines: %s", structured)
	}
	if !strings.Contains(structured, "舊連結") || !strings.Contains(structured, "留 redirect") {
		t.Fatalf("structured card text missing: %s", structured)
	}
	titled := WatchifyNotes(`<h2>注意</h2><ul><li><strong>卡片數量</strong>：別硬湊三張，沒東西就整段拿掉。</li></ul>`)
	if !strings.Contains(titled, "卡片數量") || !strings.Contains(titled, "別硬湊三張") {
		t.Fatalf("titled leftover text missing: %s", titled)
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
	if !ValidArticleID(article.ID) || article.Filename != article.ID+".html" {
		t.Fatalf("article key %#v", article)
	}
	if strings.Contains(article.Filename, "token-refresh") || strings.Contains(article.Filename, "article-") {
		t.Fatalf("filename still uses a title slug: %s", article.Filename)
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

func TestEnsureArticleIDsMigratesLegacyNames(t *testing.T) {
	workspace := t.TempDir()
	dir := Dir(workspace)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := "20261219-221133-article-flow-graph.html"
	if err := os.WriteFile(filepath.Join(dir, legacy), []byte("<html>old</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`[{"filename":"` + legacy + `","title":"Flow graph","style":"article","summary":"old","created_at":"2026-12-19T22:11:33+08:00"}]`)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	archive := &Archive{}
	if err := archive.EnsureArticleIDs(dir); err != nil {
		t.Fatal(err)
	}
	articles, _, err := ReadCatalog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 1 || !ValidArticleID(articles[0].ID) {
		t.Fatalf("migrated %#v", articles)
	}
	if articles[0].Filename != articles[0].ID+".html" {
		t.Fatalf("filename %s", articles[0].Filename)
	}
	if _, err := os.Stat(filepath.Join(dir, articles[0].Filename)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, legacy)); !os.IsNotExist(err) {
		t.Fatalf("legacy file still present: %v", err)
	}
	if articles[0].Legacy != legacy {
		t.Fatalf("legacy path not kept: %#v", articles[0])
	}
	if _, ok := FindArticle(articles, legacy); !ok {
		t.Fatal("legacy filename should still resolve")
	}
}

func TestReadContextFilesRejectsEscape(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "ok.go"), []byte("package demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ := ReadContext(workspace, []string{"../secret.txt", "ok.go", ".env"})
	if !strings.Contains(got, "package demo") {
		t.Fatalf("missing allowed file: %s", got)
	}
	if strings.Contains(got, "secret") {
		t.Fatalf("escaped path was read: %s", got)
	}
	_, used := ReadContext(workspace, []string{"../secret.txt", "ok.go", ".env", "missing.go"})
	if len(used) != 1 || used[0] != "ok.go" {
		t.Fatalf("used files %v", used)
	}
}

func TestRenderArticleShowsUsedFiles(t *testing.T) {
	html, err := RenderArticleFiles("Token refresh", "Rotate the refresh token.", `<p>Refresh happens on the server.</p>`, []string{"internal/auth.go", "cmd/spinloop/main.go"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, want := range []string{`class="note-files"`, "internal/auth.go", "cmd/spinloop/main.go"} {
		if !strings.Contains(text, want) {
			t.Fatalf("article missing %q", want)
		}
	}
	plain, err := RenderArticle("Token refresh", "Rotate the refresh token.", `<p>Refresh happens on the server.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), `class="note-files"`) {
		t.Fatal("article without files still shows the file list")
	}
}

func TestWriteToyStoresUsedFiles(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	html, err := RenderArticleFiles("Token refresh", "sample summary", `<p>Keep this note.</p>`, []string{"ok.go"})
	if err != nil {
		t.Fatal(err)
	}
	article, err := archive.WriteToyFiles(workspace, "article", "Token refresh", "sample summary", html, []string{"ok.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(article.Files) != 1 || article.Files[0] != "ok.go" {
		t.Fatalf("article files %#v", article.Files)
	}
	articles, _, err := ReadCatalog(Dir(workspace))
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 1 || len(articles[0].Files) != 1 || articles[0].Files[0] != "ok.go" {
		t.Fatalf("catalog files %#v", articles)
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
	if !strings.Contains(text, `id="catalog-search"`) || !strings.Contains(text, `id="catalog-search-run"`) || !strings.Contains(text, `/search?q=`) {
		t.Fatal("catalog should search notes")
	}
	if strings.Contains(text, `setTimeout(runSearch`) {
		t.Fatal("catalog search should wait for the Search button")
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
	if !strings.Contains(refreshed, "renderRecap") {
		t.Fatalf("current recap script missing: %s", refreshed)
	}
}

func TestGroupedCatalogShowsWorkspacePanel(t *testing.T) {
	html, err := RenderGroupedCatalog([]WorkspaceGroup{{
		ID:   "abc123",
		Name: "alpha",
		Path: "/tmp/alpha",
		Articles: []Article{{
			Filename: "note.html",
			Title:    "Alpha note",
			Style:    "article",
			Summary:  "one",
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, want := range []string{`class="workspace-group"`, `class="workspace-mark"`, `class="workspace-count"`, "1 note", "alpha"} {
		if !strings.Contains(text, want) {
			t.Fatalf("grouped catalog missing %q", want)
		}
	}
	if !strings.Contains(text, `href="/revise"`) {
		t.Fatalf("grouped catalog missing revise page link")
	}
	if !strings.Contains(text, `href="/w/abc123/map"`) {
		t.Fatal("grouped catalog missing workspace map link")
	}
	if strings.Contains(text, `href="/map"`) {
		t.Fatal("grouped catalog still has a global map link")
	}
	if !strings.Contains(text, `id="catalog-search"`) || !strings.Contains(text, `id="catalog-search-run"`) {
		t.Fatal("grouped catalog missing search box")
	}
}

func TestEnsurePromptPanel(t *testing.T) {
	old := `<html><body><main class="container"><div id="job-status"></div><header class="page-head"><h1>Old note</h1></header><article class="explain"><p>Hi</p></article></main></body></html>`
	got := EnsurePromptPanel(old)
	for _, want := range []string{`class="container article-page"`, `class="article-layout"`, `id="next-prompt"`, `id="prompt-chat"`, `id="prompt-revise"`, `id="prompt-bad"`, "reviseNextPrompt", ">Revise</h2>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt panel missing %q: %s", want, got)
		}
	}
	if strings.Count(got, `id="next-prompt"`) != 1 {
		t.Fatalf("prompt panel injected twice: %s", got)
	}
	again := EnsurePromptPanel(got)
	if strings.Count(again, `id="next-prompt"`) != 1 || strings.Count(again, "function loadNextPrompt") != 1 || strings.Count(again, `id="prompt-revise"`) != 1 {
		t.Fatalf("prompt panel was not idempotent: %s", again)
	}
	stale := `<html><body><main class="container article-page"><div class="article-layout"><aside class="prompt-panel"><textarea id="next-prompt"></textarea><button id="prompt-save">Save</button></aside></div></main><script>function loadNextPrompt(){}</script></body></html>`
	upgraded := EnsurePromptPanel(stale)
	if !strings.Contains(upgraded, `id="prompt-revise"`) || !strings.Contains(upgraded, "reviseNextPrompt") {
		t.Fatalf("stale prompt panel was not upgraded: %s", upgraded)
	}
	if !strings.Contains(upgraded, "box.value = revised") || strings.Contains(upgraded, `box.value = ""`) {
		t.Fatalf("upgraded prompt panel does not fill the textarea: %s", upgraded)
	}
	if strings.Contains(upgraded, `id="prompt-save"`) {
		t.Fatalf("upgraded prompt panel still has Save: %s", upgraded)
	}
	if strings.Contains(upgraded, `id="prompt-good"`) || !strings.Contains(upgraded, `id="prompt-bad"`) {
		t.Fatalf("upgraded prompt panel missing Bad button: %s", upgraded)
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

func TestEmptyWorkspaceHasNoCatalogReviseBox(t *testing.T) {
	html, err := RenderGroupedCatalog([]WorkspaceGroup{{
		ID:       "abc123",
		Name:     "alpha",
		Path:     "/tmp/alpha",
		Articles: []Article{},
	}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if strings.Contains(text, "First prompt") || strings.Contains(text, `id="next-prompt"`) {
		t.Fatalf("empty workspace still shows catalog revise box: %s", text)
	}
	if !strings.Contains(text, `href="/revise"`) {
		t.Fatal("catalog missing revise page link")
	}
}

func TestRenderRevisePage(t *testing.T) {
	html, err := RenderRevisePage()
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, want := range []string{"Revise", `id="revise-draft"`, `id="revise-run"`, "expand the text you paste here a little"} {
		if !strings.Contains(text, want) {
			t.Fatalf("revise page missing %q", want)
		}
	}
	for _, avoid := range []string{"article_id", "revise-article", `id="prompt-chat"`, "First prompt"} {
		if strings.Contains(text, avoid) {
			t.Fatalf("revise page should not mention %q", avoid)
		}
	}
}
