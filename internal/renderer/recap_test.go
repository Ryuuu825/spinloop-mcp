package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRecap(t *testing.T) {
	raw := "```json\n" + `{
	  "changed": ["加咗 done recap。", "article 頁會顯示 files touched。"],
	  "files": ["cmd/spinloop/main.go", "cmd/spinloop/main.go", "internal/renderer/recap.go"],
	  "leftover": "未做 browser verify。"
	}` + "\n```"
	got, err := ParseRecap(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Changed) != 2 || got.Changed[0] != "加咗 done recap。" {
		t.Fatalf("changed = %#v", got.Changed)
	}
	if len(got.Files) != 2 || got.Files[0] != "cmd/spinloop/main.go" {
		t.Fatalf("files = %#v", got.Files)
	}
	if got.Leftover != "未做 browser verify。" {
		t.Fatalf("leftover = %q", got.Leftover)
	}
}

func TestParseRecapRejectsEmpty(t *testing.T) {
	if _, err := ParseRecap(`{"changed":[],"files":[],"leftover":""}`); err == nil {
		t.Fatal("empty recap should fail")
	}
	if _, err := ParseRecap("not json"); err == nil {
		t.Fatal("invalid recap should fail")
	}
}

func TestStatusKeepsRecap(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	recap := Recap{
		Changed:  []string{"寫咗 recap。"},
		Files:    []string{"internal/renderer/recap.go"},
		Leftover: "仲未 reload MCP。",
	}
	if err := archive.SetStatus(workspace, Status{
		State:      "done",
		Title:      "Short recap",
		Message:    "Recap is ready.",
		RecapState: "ready",
		Recap:      &recap,
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{`"recap_state": "ready"`, `"changed"`, "internal/renderer/recap.go", "仲未 reload MCP。"} {
		if !strings.Contains(text, want) {
			t.Fatalf("status missing %q: %s", want, text)
		}
	}
}

func TestLatestArticle(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	html, err := RenderArticle("First", "one", `<p>One</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToyFiles(workspace, "article", "First", "one", html, []string{"old.go"}); err != nil {
		t.Fatal(err)
	}
	html, err = RenderArticle("Second", "two", `<p>Two</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.WriteToyFiles(workspace, "article", "Second", "two", html, []string{"new.go"}); err != nil {
		t.Fatal(err)
	}
	got, ok := LatestArticle(Dir(workspace))
	if !ok {
		t.Fatal("missing latest article")
	}
	if got.Title != "Second" || len(got.Files) != 1 || got.Files[0] != "new.go" {
		t.Fatalf("latest = %#v", got)
	}
}
