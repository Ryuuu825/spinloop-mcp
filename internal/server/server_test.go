package server

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/renderer"
)

func isolateRegistry(t *testing.T) {
	t.Helper()
	t.Setenv("SPINLOOP_WORKSPACES", filepath.Join(t.TempDir(), "workspaces.json"))
}

func TestServesCatalog(t *testing.T) {
	isolateRegistry(t)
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
	if resp.StatusCode != 200 || !strings.Contains(string(body), "Session notes") {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestDeleteArticle(t *testing.T) {
	isolateRegistry(t)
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

func TestServesArticleStatusBanner(t *testing.T) {
	isolateRegistry(t)
	dir := t.TempDir()
	article := []byte(`<!DOCTYPE html><html><body><main class="container"><h1>Old note</h1></main></body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "note.html"), article, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(`{"state":"done","title":"Live status"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(nil)
	s.SetRoot(dir)
	if err := s.Start(17632); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL() + "/note.html")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if !strings.Contains(text, `id="job-status"`) || !strings.Contains(text, `status.json`) {
		t.Fatalf("article page missing live status: %s", text)
	}
	if !strings.Contains(text, "Primary agent finished") {
		t.Fatalf("article page missing current done banner: %s", text)
	}
}

func TestServesArticleRewritesStaleDoneBanner(t *testing.T) {
	isolateRegistry(t)
	dir := t.TempDir()
	article := []byte(`<!DOCTYPE html><html><body><main class="container"><div id="job-status"></div><h1>Old note</h1></main><script>function renderJobStatus(){ strong.textContent = (status.title || "Job") + " is done"; }</script></body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "note.html"), article, 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(nil)
	s.SetRoot(dir)
	if err := s.Start(17832); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL() + "/note.html")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if strings.Contains(text, `" is done"`) {
		t.Fatalf("stale done banner remained: %s", text)
	}
	if !strings.Contains(text, "Primary agent finished") {
		t.Fatalf("current done banner missing: %s", text)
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
		`name="explain_model"`,
		`name="revise_model"`,
		`name="embed_model"`,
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
		BaseURL:      "http://example.test/v1",
		APIKey:       "secret-key-value",
		Model:        "test-model",
		ExplainModel: "test-model",
		ReviseModel:  "revise-model",
		EmbedModel:   "qwen3-embedding-8b",
		Timeout:      120 * time.Second,
		Port:         7432,
	}
}

func (s *structStore) Path() string { return s.path }

func (s *structStore) Save(config.Values) error { return nil }

func TestGroupedWorkspacesCatalog(t *testing.T) {
	isolateRegistry(t)

	one := t.TempDir()
	two := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Alpha note", "one", `<p>Alpha body</p>`)
	if err != nil {
		t.Fatal(err)
	}
	first, err := archive.WriteToy(one, "article", "Alpha note", "one", html)
	if err != nil {
		t.Fatal(err)
	}
	html, err = renderer.RenderArticle("Beta note", "two", `<p>Beta body</p>`)
	if err != nil {
		t.Fatal(err)
	}
	second, err := archive.WriteToy(two, "article", "Beta note", "two", html)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(one); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(two); err != nil {
		t.Fatal(err)
	}

	s := New(nil)
	s.SetArchive(archive)
	if err := s.Start(18032); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(s.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if !strings.Contains(text, "Alpha note") || !strings.Contains(text, "Beta note") {
		t.Fatalf("grouped catalog missing notes: %s", text)
	}
	if !strings.Contains(text, filepath.Base(one)) || !strings.Contains(text, filepath.Base(two)) {
		t.Fatalf("grouped catalog missing workspace names: %s", text)
	}
	if !strings.Contains(text, `class="workspace-count"`) || !strings.Contains(text, "1 note") {
		t.Fatalf("grouped catalog missing workspace counts: %s", text)
	}
	if !strings.Contains(text, `href="/w/`+config.WorkspaceID(one)+`/map"`) || !strings.Contains(text, `href="/w/`+config.WorkspaceID(two)+`/map"`) {
		t.Fatalf("grouped catalog missing workspace map links: %s", text)
	}

	id := config.WorkspaceID(one)
	articleResp, err := http.Get(s.URL() + "/w/" + id + "/" + first.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer articleResp.Body.Close()
	articleBody, _ := io.ReadAll(articleResp.Body)
	if articleResp.StatusCode != 200 || !strings.Contains(string(articleBody), "Alpha body") {
		t.Fatalf("workspace article status %d", articleResp.StatusCode)
	}

	del, err := http.PostForm(s.URL()+"/delete", url.Values{
		"workspace": {config.WorkspaceID(two)},
		"filename":  {second.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer del.Body.Close()
	if del.StatusCode != 200 {
		t.Fatalf("delete status %d", del.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(two), second.Filename)); !os.IsNotExist(err) {
		t.Fatalf("beta article still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(one), first.Filename)); err != nil {
		t.Fatalf("alpha article missing after other workspace delete: %v", err)
	}

	legacy := "20261219-221133-article-flow-graph.html"
	if err := os.Rename(filepath.Join(renderer.Dir(one), first.Filename), filepath.Join(renderer.Dir(one), legacy)); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`[{"filename":"` + legacy + `","title":"Alpha note","style":"article","summary":"one","created_at":"2026-12-19T22:11:33+08:00"}]`)
	if err := os.WriteFile(filepath.Join(renderer.Dir(one), "manifest.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	redir, err := http.Get(s.URL() + "/w/" + id + "/" + legacy)
	if err != nil {
		t.Fatal(err)
	}
	defer redir.Body.Close()
	if redir.StatusCode != 200 || !strings.Contains(redir.Request.URL.Path, "/w/"+id+"/") || strings.Contains(redir.Request.URL.Path, "20261219") {
		t.Fatalf("legacy path did not resolve to an id: %s status %d", redir.Request.URL.Path, redir.StatusCode)
	}
}

func TestServesMermaidAndWalkthroughGraph(t *testing.T) {
	isolateRegistry(t)
	dir := t.TempDir()
	article := []byte(`<!DOCTYPE html><html><body><main class="container"><article class="explain"><h2>怎麼走</h2><ol><li>讀 cookie</li><li>過期就刷新</li></ol><h2>注意</h2><ul><li>舊檔唔好即刻刪，留返 redirect</li></ul></article></main></body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "note.html"), article, 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(nil)
	s.SetRoot(dir)
	if err := s.Start(18132); err != nil {
		t.Fatal(err)
	}

	js, err := http.Get(s.URL() + "/mermaid.min.js")
	if err != nil {
		t.Fatal(err)
	}
	defer js.Body.Close()
	jsBody, _ := io.ReadAll(js.Body)
	if js.StatusCode != 200 || !strings.Contains(string(jsBody), "mermaid") {
		t.Fatalf("mermaid js status %d", js.StatusCode)
	}

	for _, asset := range []struct {
		path string
		want string
	}{
		{"/marked.min.js", "marked v15.0.12"},
		{"/purify.min.js", "DOMPurify 3.2.6"},
	} {
		resp, err := http.Get(s.URL() + asset.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(body), asset.want) {
			t.Fatalf("%s status %d", asset.path, resp.StatusCode)
		}
	}

	resp, err := http.Get(s.URL() + "/note.html")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if !strings.Contains(text, `class="mermaid"`) || !strings.Contains(text, "flowchart TD") || !strings.Contains(text, "/mermaid.min.js") {
		t.Fatalf("article missing walkthrough graph: %s", text)
	}
	if strings.Contains(text, "<ol>") {
		t.Fatalf("walkthrough list remained: %s", text)
	}
	if !strings.Contains(text, `class="watch-list"`) || !strings.Contains(text, "舊檔唔好即刻刪") {
		t.Fatalf("article missing watch-out cards: %s", text)
	}
	if !strings.Contains(text, `id="next-prompt"`) || !strings.Contains(text, `class="article-layout"`) {
		t.Fatalf("article missing prompt revise panel: %s", text)
	}
}

func TestNextPromptSaveAndLoad(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Token refresh", "sample summary", `<p>Keep this note.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Token refresh", "sample summary", html); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	id := config.WorkspaceID(workspace)
	articles, _, err := renderer.ReadCatalog(renderer.Dir(workspace))
	if err != nil || len(articles) == 0 {
		t.Fatal("missing article")
	}
	articleID := articles[0].ID

	s := New(nil)
	s.SetArchive(archive)
	s.SetRoot(renderer.Dir(workspace))
	if err := s.Start(18232); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Post(s.URL()+"/w/"+id+"/next-prompt", "application/json", strings.NewReader(`{"prompt":"Revise the catalog copy.","article_id":"`+articleID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("save status %d", resp.StatusCode)
	}

	got, err := http.Get(s.URL() + "/w/" + id + "/next-prompt?article_id=" + articleID)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Body.Close()
	body, _ := io.ReadAll(got.Body)
	if got.StatusCode != 200 || !strings.Contains(string(body), "Revise the catalog copy.") {
		t.Fatalf("load status %d body %q", got.StatusCode, body)
	}

	other, err := http.Get(s.URL() + "/w/" + id + "/next-prompt?article_id=aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Body.Close()
	otherBody, _ := io.ReadAll(other.Body)
	if other.StatusCode != 200 || strings.Contains(string(otherBody), "Revise the catalog copy.") {
		t.Fatalf("other article leaked session: %s", otherBody)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(workspace), "next-prompt.txt")); !os.IsNotExist(err) {
		t.Fatalf("save wrote next-prompt.txt: %v", err)
	}
}

type stubReviser struct {
	gotSystem string
	gotUser   string
}

func (s *stubReviser) CompleteText(ctx context.Context, system, user string) (string, error) {
	s.gotSystem = system
	s.gotUser = user
	return "Make the next prompt panel send Revise to the secondary model.", nil
}

func TestReviseNextPromptUsesSecondaryModel(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Token refresh", "sample summary", `<p>Keep this note.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Token refresh", "sample summary", html); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	id := config.WorkspaceID(workspace)
	reviser := &stubReviser{}

	s := New(nil)
	s.SetArchive(archive)
	s.SetReviser(reviser)
	s.SetRoot(renderer.Dir(workspace))
	if err := s.Start(18332); err != nil {
		t.Fatal(err)
	}

	articles, _, err := renderer.ReadCatalog(renderer.Dir(workspace))
	if err != nil || len(articles) == 0 {
		t.Fatal("missing article")
	}
	articleID := articles[0].ID
	resp, err := http.Post(s.URL()+"/w/"+id+"/next-prompt/revise", "application/json", strings.NewReader(`{"prompt":"revise this textarea","title":"Token refresh","article":"Keep this note.","article_id":"`+articleID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(body), "secondary model") {
		t.Fatalf("revise status %d body %q", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"original":"revise this textarea"`) || !strings.Contains(string(body), `"revised":`) {
		t.Fatalf("revise chat missing original or revised: %s", body)
	}
	if !strings.Contains(reviser.gotUser, "revise this textarea") || !strings.Contains(reviser.gotUser, "Token refresh") || !strings.Contains(reviser.gotUser, "Keep this note.") {
		t.Fatalf("reviser missing draft context: %q", reviser.gotUser)
	}

	reviser.gotUser = ""
	bad, err := http.Post(s.URL()+"/w/"+id+"/next-prompt/revise", "application/json", strings.NewReader(`{"prompt":"revise this textarea","title":"Token refresh","article":"Keep this note.","article_id":"`+articleID+`","bad":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Body.Close()
	if bad.StatusCode != 200 {
		t.Fatalf("bad revise status %d", bad.StatusCode)
	}
	if !strings.Contains(reviser.gotUser, "revise this textarea") || strings.Contains(reviser.gotUser, "<open_article>") || strings.Contains(reviser.gotUser, "Token refresh") || strings.Contains(reviser.gotUser, "Keep this note.") {
		t.Fatalf("bad revise still used article context: %q", reviser.gotUser)
	}

	reviser.gotUser = ""
	fallback, err := http.Post(s.URL()+"/w/"+id+"/next-prompt/revise", "application/json", strings.NewReader(`{"prompt":"revise again","article_id":"`+articleID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer fallback.Body.Close()
	if fallback.StatusCode != 200 {
		t.Fatalf("fallback revise status %d", fallback.StatusCode)
	}
	if !strings.Contains(reviser.gotUser, "Token refresh") || !strings.Contains(reviser.gotUser, "Keep this note.") {
		t.Fatalf("server did not fill article context: %q", reviser.gotUser)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(workspace), "next-prompt.txt")); !os.IsNotExist(err) {
		t.Fatalf("revise wrote next-prompt.txt: %v", err)
	}

	own, err := http.Get(s.URL() + "/w/" + id + "/next-prompt?article_id=" + articleID)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Body.Close()
	ownBody, _ := io.ReadAll(own.Body)
	if !strings.Contains(string(ownBody), "revise this textarea") || !strings.Contains(string(ownBody), "revise again") {
		t.Fatalf("article session missing revise turns: %s", ownBody)
	}

	other, err := http.Get(s.URL() + "/w/" + id + "/next-prompt?article_id=bbbbbbbbbbbb")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Body.Close()
	otherBody, _ := io.ReadAll(other.Body)
	if strings.Contains(string(otherBody), "revise this textarea") || strings.Contains(string(otherBody), "revise again") {
		t.Fatalf("previous revision session leaked: %s", otherBody)
	}
}

func TestStaysWithDraft(t *testing.T) {
	if staysWithDraft("hi", "Implement per-article revise sessions: store each article draft and conversation under its own article_id.") {
		t.Fatal("invented article task should not count as a revision of hi")
	}
	if !staysWithDraft("hi", "hi") {
		t.Fatal("same short draft should stay")
	}
	if !staysWithDraft("revise this textarea", "Make the next prompt panel send Revise to the secondary model.") {
		t.Fatal("light rewrite that keeps the draft word should stay")
	}
	if !staysWithDraft("add a file list on the article", "Add a compact file list on the article page. Show only the files the note actually read, and hide the list when no files were used.") {
		t.Fatal("modest expansion that keeps the draft request should stay")
	}
}

type driftingReviser struct{}

func (d driftingReviser) CompleteText(ctx context.Context, system, user string) (string, error) {
	return "Implement per-article revise sessions: store each article’s draft and conversation under its own article_id, load only that article’s session when opened, save edits back to the same session, and write to next-prompt.txt when handing off to the main chat.", nil
}

func TestReviseKeepsUnrelatedDraft(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Per-article revise session", "sample summary", `<p>Each article has its own session.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Per-article revise session", "sample summary", html); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	id := config.WorkspaceID(workspace)
	articles, _, err := renderer.ReadCatalog(renderer.Dir(workspace))
	if err != nil || len(articles) == 0 {
		t.Fatal("missing article")
	}

	s := New(nil)
	s.SetArchive(archive)
	s.SetReviser(driftingReviser{})
	s.SetRoot(renderer.Dir(workspace))
	if err := s.Start(18432); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Post(s.URL()+"/w/"+id+"/next-prompt/revise", "application/json", strings.NewReader(`{"prompt":"hi","title":"Per-article revise session","article":"Each article has its own session.","article_id":"`+articles[0].ID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("revise status %d body %q", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"revised":"hi"`) {
		t.Fatalf("revise invented a new task: %s", body)
	}
}

func TestWaitingPageDoesNotMetaRefresh(t *testing.T) {
	isolateRegistry(t)
	s := New(nil)
	if err := s.Start(17732); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	text := string(body)
	if strings.Contains(text, `http-equiv="refresh"`) {
		t.Fatal("waiting page should not meta-refresh")
	}
	if !strings.Contains(text, `fetch("/manifest.json"`) {
		t.Fatal("waiting page should poll for the catalog")
	}
	if !strings.Contains(text, `data.workspaces`) {
		t.Fatal("waiting page should accept a grouped catalog")
	}
}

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

func TestCatalogLinksStandaloneRevisePage(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Latest note", "latest summary", `<p>Latest body.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Latest note", "latest summary", html); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}

	s := New(nil)
	s.SetArchive(archive)
	s.SetRoot(renderer.Dir(workspace))
	if err := s.Start(18332); err != nil {
		t.Fatal(err)
	}

	catalog, err := http.Get(s.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Body.Close()
	catalogBody, _ := io.ReadAll(catalog.Body)
	text := string(catalogBody)
	if catalog.StatusCode != 200 || !strings.Contains(text, `href="/revise"`) || strings.Contains(text, `class="prompt-panel catalog-revise"`) {
		t.Fatalf("catalog missing standalone revise link")
	}

	page, err := http.Get(s.URL() + "/revise")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	pageBody, _ := io.ReadAll(page.Body)
	if page.StatusCode != 200 || !strings.Contains(string(pageBody), `id="revise-draft"`) || strings.Contains(string(pageBody), "article_id") {
		t.Fatalf("revise page status %d body %q", page.StatusCode, pageBody)
	}
}

func TestStandaloneReviseDoesNotStoreSession(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	if err := archive.EnsureCatalog(workspace); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}

	reviser := &stubReviser{}
	s := New(nil)
	s.SetArchive(archive)
	s.SetRoot(renderer.Dir(workspace))
	s.SetReviser(reviser)
	if err := s.Start(18432); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Post(s.URL()+"/revise", "application/json", strings.NewReader(`{"prompt":"Make the next prompt panel send Revise to the secondary model."}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(body), "Make the next prompt panel send Revise to the secondary model.") {
		t.Fatalf("revise status %d body %q", resp.StatusCode, body)
	}
	if strings.Contains(reviser.gotUser, "<open_article>") || strings.Contains(strings.ToLower(reviser.gotUser), "workspace") || strings.Contains(strings.ToLower(reviser.gotUser), "article") {
		t.Fatalf("standalone revise sent extra context: %s", reviser.gotUser)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(workspace), "revise")); !os.IsNotExist(err) {
		t.Fatalf("standalone revise stored a session: %v", err)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(workspace), "next-prompt.txt")); !os.IsNotExist(err) {
		t.Fatalf("standalone revise wrote next-prompt.txt: %v", err)
	}
}

type fakeEmbedder struct{}

func (fakeEmbedder) EmbedModel() string { return "qwen3-embedding-8b" }

func (fakeEmbedder) Embed(_ context.Context, inputs []string) ([][]float32, error) {
	out := make([][]float32, len(inputs))
	for i, input := range inputs {
		text := strings.ToLower(input)
		switch {
		case strings.Contains(text, "redirect") || strings.Contains(text, "舊路徑") || strings.Contains(text, "301"):
			out[i] = []float32{1, 0}
		default:
			out[i] = []float32{0, 1}
		}
	}
	return out, nil
}

func TestCatalogSearchRanksEmbeddedNotes(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Keep old redirect", "Leave a 301.", `<p>舊路徑仲開到。</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Keep old redirect", "Leave a 301.", html); err != nil {
		t.Fatal(err)
	}
	html, err = renderer.RenderArticle("Revise prompt", "Edit the draft.", `<p>Rewrite the next prompt.</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToy(workspace, "article", "Revise prompt", "Edit the draft.", html); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}

	s := New(nil)
	s.SetArchive(archive)
	s.SetEmbedder(fakeEmbedder{})
	if err := s.Start(18532); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(s.URL() + "/search?q=" + url.QueryEscape("舊路徑"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload struct {
		Hits []renderer.SearchHit `json:"hits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || len(payload.Hits) == 0 || payload.Hits[0].Title != "Keep old redirect" {
		t.Fatalf("search hits %#v status %d", payload.Hits, resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(renderer.Dir(workspace), "embeddings.json")); err != nil {
		t.Fatalf("missing embeddings index: %v", err)
	}
}

type countingEmbedder struct {
	fakeEmbedder
	mu     sync.Mutex
	calls  int
	inputs int
}

func (c *countingEmbedder) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	c.mu.Lock()
	c.calls++
	c.inputs += len(inputs)
	c.mu.Unlock()
	return c.fakeEmbedder.Embed(ctx, inputs)
}

func TestCatalogSearchReusesCachedQueryEmbedding(t *testing.T) {
	isolateRegistry(t)
	workspace := t.TempDir()
	archive := &renderer.Archive{}
	html, err := renderer.RenderArticle("Keep old redirect", "Leave a 301.", `<p>舊路徑仲開到。</p>`)
	if err != nil {
		t.Fatal(err)
	}
	article, err := archive.WriteToy(workspace, "article", "Keep old redirect", "Leave a 301.", html)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}

	embedder := &countingEmbedder{}
	s := New(nil)
	s.SetArchive(archive)
	s.SetEmbedder(embedder)
	s.IndexArticle(workspace, article)
	if err := s.Start(18542); err != nil {
		t.Fatal(err)
	}

	search := func() {
		t.Helper()
		resp, err := http.Get(s.URL() + "/search?q=" + url.QueryEscape("舊路徑"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var payload struct {
			Hits []renderer.SearchHit `json:"hits"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || len(payload.Hits) == 0 || payload.Hits[0].Title != "Keep old redirect" {
			t.Fatalf("search hits %#v status %d", payload.Hits, resp.StatusCode)
		}
	}

	search()
	embedder.mu.Lock()
	firstCalls, firstInputs := embedder.calls, embedder.inputs
	embedder.mu.Unlock()
	if firstCalls != 2 || firstInputs != 2 {
		t.Fatalf("first search calls=%d inputs=%d", firstCalls, firstInputs)
	}

	search()
	embedder.mu.Lock()
	defer embedder.mu.Unlock()
	if embedder.calls != firstCalls || embedder.inputs != firstInputs {
		t.Fatalf("cached search re-embedded: calls=%d inputs=%d", embedder.calls, embedder.inputs)
	}
}

type stubTutor struct {
	answer string
}

func (s stubTutor) CompleteText(_ context.Context, _, user string) (string, error) {
	if !strings.Contains(user, "embedSearch") {
		return "missing map context", nil
	}
	return s.answer, nil
}

func TestMapPageAndAsk(t *testing.T) {
	isolateRegistry(t)
	s := New(nil)
	s.SetEmbedder(fakeEmbedder{})
	s.SetTutor(stubTutor{answer: "embedSearch reuses cached vectors."})
	if err := s.Start(18552); err != nil {
		t.Fatal(err)
	}

	page, err := http.Get(s.URL() + "/map")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	raw, _ := io.ReadAll(page.Body)
	text := string(raw)
	for _, want := range []string{"Workspace map", "This project", "Changes in this workspace", "internal/server/search.go", "package server", `id="map-ask-run"`, `src="/marked.min.js"`, `src="/purify.min.js"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("map page missing %q", want)
		}
	}

	resp, err := http.Post(s.URL()+"/map/ask", "application/json", strings.NewReader(`{"question":"How does embedSearch avoid wasting tokens?"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload struct {
		Answer string `json:"answer"`
		Hits   []struct {
			Node struct {
				Name string `json:"name"`
				File string `json:"file"`
			} `json:"node"`
		} `json:"hits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || payload.Answer != "embedSearch reuses cached vectors." {
		t.Fatalf("ask %#v status %d", payload, resp.StatusCode)
	}
	if len(payload.Hits) == 0 {
		t.Fatal("ask returned no map hits")
	}

	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("Temp map workspace.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	id := config.WorkspaceID(workspace)
	mapped, err := http.Get(s.URL() + "/w/" + id + "/map")
	if err != nil {
		t.Fatal(err)
	}
	defer mapped.Body.Close()
	mappedRaw, _ := io.ReadAll(mapped.Body)
	mappedText := string(mappedRaw)
	if mapped.StatusCode != 200 || !strings.Contains(mappedText, workspace) || !strings.Contains(mappedText, "Temp map workspace.") {
		t.Fatalf("workspace map status %d body %q", mapped.StatusCode, mappedText)
	}
	if !strings.Contains(mappedText, `class="map-markdown"`) {
		t.Fatal("workspace map did not render README as markdown")
	}
	if strings.Contains(mappedText, "internal/server/search.go") {
		t.Fatal("other workspace map fell back to Spinloop files")
	}
	missing, err := http.Get(s.URL() + "/w/missing-workspace/map")
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing workspace map status %d", missing.StatusCode)
	}
}
