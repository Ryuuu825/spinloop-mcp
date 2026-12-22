package sysmap

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildFindsSearchFunctions(t *testing.T) {
	root := FindRoot()
	if root == "" {
		t.Fatal("missing repo root")
	}
	got := Build(root)
	if got.Fallback {
		t.Fatal("expected a live repo map")
	}
	foundFile := false
	foundFn := false
	for _, node := range got.Nodes {
		if node.ID == "file:internal/server/search.go" {
			foundFile = true
		}
		if node.File == "internal/server/search.go" && node.Name == "embedSearch" {
			foundFn = true
			if !strings.Contains(node.Excerpt, "func") || !strings.Contains(node.Excerpt, "embedSearch") {
				t.Fatalf("embedSearch excerpt %q", node.Excerpt)
			}
		}
	}
	if !foundFile || !foundFn {
		t.Fatalf("map missing search nodes: file=%v func=%v", foundFile, foundFn)
	}
	if !strings.Contains(got.Mermaid, "internal") {
		t.Fatal("flow map missing workspace packages")
	}
	if got.Brief == "" || got.Start == "" {
		t.Fatalf("map brief/start missing: %#v", got)
	}
	if !strings.Contains(got.System.Where, root) {
		t.Fatalf("workspace 5W1H where = %q", got.System.Where)
	}
	if !strings.Contains(strings.ToLower(got.System.What), "mcp") && !strings.Contains(got.System.What, "spinloop") {
		t.Fatalf("workspace 5W1H what = %q", got.System.What)
	}
}

func TestReadmeLeadSkipsReleaseBanner(t *testing.T) {
	root := t.TempDir()
	readme := "# spinloop-mcp\n\n1.1.0. Licensed under MIT. Release notes are in `CHANGELOG.md`.\n\nLocal MCP server that turns a short coding handoff into an explanation page.\n"
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Workspace5W1H(root)
	if !strings.Contains(got.What, "Local MCP server") || strings.Contains(got.What, "Licensed under MIT") {
		t.Fatalf("workspace 5W1H what = %q", got.What)
	}
}

func TestWorkspaceChange5W1HUsesGitStatus(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n\nA tiny workspace for map tests.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Workspace5W1H(root)
	if got.Where != root || !strings.Contains(got.What, "tiny workspace") {
		t.Fatalf("workspace 5W1H %#v", got)
	}
	changes := WorkspaceChange5W1H(root)
	if !strings.Contains(changes.What, "No uncommitted changes") {
		t.Fatalf("change 5W1H %#v", changes)
	}

	runGit(t, root, "init")
	runGit(t, root, "add", "README.md")
	runGit(t, root, "-c", "user.name=spinloop", "-c", "user.email=spinloop@test", "commit", "-m", "seed")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n\nA tiny workspace for map tests.\nDirty README.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	live := WorkspaceChange5W1H(root)
	if strings.Contains(live.What, " EADME.md") || strings.Contains(live.What, "in EADME.md") {
		t.Fatalf("porcelain path clipped: %q", live.What)
	}
	if !strings.Contains(live.What, "README.md") {
		t.Fatalf("change 5W1H missing README.md: %q", live.What)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestRankAskHitsPrefersSearchQuestion(t *testing.T) {
	nodes := []Node{
		{ID: "func:internal/server/search.go:embedSearch", Kind: "func", File: "internal/server/search.go", Name: "embedSearch", Summary: "Reuses cached note vectors and query vectors.", Text: "embedSearch cached vectors"},
		{ID: "func:internal/server/server.go:handleSettings", Kind: "func", File: "internal/server/server.go", Name: "handleSettings", Summary: "Saves settings.", Text: "settings"},
	}
	hits := RankAskHits("embedSearch cache", nodes, []float32{1, 0}, map[string][]float32{
		"func:internal/server/search.go:embedSearch":    {1, 0},
		"func:internal/server/server.go:handleSettings": {0, 1},
	})
	if len(hits) == 0 || hits[0].Node.Name != "embedSearch" {
		t.Fatalf("hits %#v", hits)
	}

	keyword := RankAskHits("How does embedSearch avoid wasting tokens?", []Node{
		{ID: "file:internal/config/config.go", Kind: "file", File: "internal/config/config.go", Name: "internal/config/config.go", Summary: "Loads defaults, .env files, and process env.", Text: "defaults"},
		{ID: "func:internal/server/search.go:embedSearch", Kind: "func", File: "internal/server/search.go", Name: "embedSearch", Summary: "Reuses cached note vectors.", Text: "embedSearch cached vectors"},
	}, nil, nil)
	if len(keyword) == 0 || keyword[0].Node.Name != "embedSearch" {
		t.Fatalf("keyword hits %#v", keyword)
	}
}

func TestBuildReadsWorkspaceSourceAndSkipsSecrets(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Notes\n\nA notes app for map source tests.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app.py"), []byte("def save_note(title):\n    return title.strip()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SPINLOOP_API_KEY=secret-value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Build(root)
	if got.Fallback {
		t.Fatal("expected a live source map")
	}
	found := false
	for _, node := range got.Nodes {
		if strings.Contains(node.Text, "secret-value") || strings.Contains(node.File, ".env") {
			t.Fatalf("secret leaked into map: %#v", node)
		}
		if node.File == "app.py" && strings.Contains(node.Excerpt, "save_note") {
			found = true
		}
		if strings.Contains(node.File, "internal/server/search.go") {
			t.Fatal("non-Go workspace fell back to Spinloop files")
		}
	}
	if !found {
		t.Fatalf("map missing app.py source: %#v", got.Nodes)
	}
	hits := RankAskHits("How does save_note work?", got.Nodes, nil, nil)
	if len(hits) == 0 || hits[0].Node.File != "app.py" {
		t.Fatalf("ask hits %#v", hits)
	}
	if !strings.Contains(AskContext(hits), "save_note") {
		t.Fatalf("ask context missing source: %s", AskContext(hits))
	}
}

func TestAskRetrievesNamedGuideFile(t *testing.T) {
	root := FindRoot()
	if root == "" {
		t.Fatal("missing repo root")
	}
	got := Build(root)
	foundGuide := false
	foundBlurbs := false
	for _, node := range got.Nodes {
		if node.File == "internal/sysmap/guide.go" && node.Kind == "file" && strings.Contains(node.Excerpt, "func FileGuides") {
			foundGuide = true
		}
		if node.File == "internal/sysmap/guide.go" && node.Name == "functionBlurbs" {
			foundBlurbs = true
		}
	}
	if !foundGuide || !foundBlurbs {
		t.Fatalf("guide.go index file=%v blurbs=%v", foundGuide, foundBlurbs)
	}
	hits := RankAskHits("Explain internal/sysmap/guide.go, what it exports, and how it fits into the workspace.", got.Nodes, nil, nil)
	if len(hits) == 0 || hits[0].Node.File != "internal/sysmap/guide.go" {
		t.Fatalf("named file hits %#v", hits)
	}
	context := AskContext(hits)
	if !strings.Contains(context, "func FileGuides") || !strings.Contains(context, "functionBlurbs") {
		t.Fatalf("ask context missing guide.go source: %s", context)
	}
	if strings.Contains(hits[0].Node.Excerpt, "package config") {
		t.Fatal("named guide.go question returned a config header")
	}
	for _, hit := range hits {
		if hit.Node.File != "internal/sysmap/guide.go" {
			t.Fatalf("named guide.go question leaked %s", hit.Node.File)
		}
	}
}

func TestAskMarkdownQuestionKeepsRelatedFiles(t *testing.T) {
	root := FindRoot()
	if root == "" {
		t.Fatal("missing repo root")
	}
	got := Build(root)
	hits := RankAskHits("markdown 格式化", got.Nodes, nil, nil)
	if len(hits) == 0 {
		t.Fatal("markdown question returned no hits")
	}
	foundMarkdown := false
	for _, hit := range hits {
		if strings.Contains(hit.Node.File, "prompts.go") {
			t.Fatalf("unrelated prompt file in hits: %#v", hits)
		}
		if hit.Node.File == "internal/renderer/markdown.go" {
			foundMarkdown = true
		}
		if hit.Node.File != "internal/renderer/markdown.go" {
			t.Fatalf("markdown question leaked %s", hit.Node.File)
		}
	}
	if !foundMarkdown {
		t.Fatalf("markdown.go missing from hits: %#v", hits)
	}

	related := RankAskHits("How does catalog search avoid wasting tokens?", got.Nodes, nil, nil)
	if len(related) == 0 {
		t.Fatal("search question returned no hits")
	}
	for _, hit := range related {
		if strings.Contains(hit.Node.File, "prompts.go") || strings.Contains(hit.Node.File, "markdown.go") {
			t.Fatalf("search question leaked %s", hit.Node.File)
		}
	}
}
