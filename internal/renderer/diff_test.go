package renderer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceDiffFiltersSecretsAndArchive(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required")
	}
	root, err := os.MkdirTemp(".", "spinloop-diff-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	runGit(t, root, "init", "--template=")
	runGit(t, root, "config", "user.email", "spinloop@example.com")
	runGit(t, root, "config", "user.name", "Spinloop")
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "main.go")
	runGit(t, root, "commit", "-m", "init")

	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc recap() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SPINLOOP_API_KEY=secret-value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".agent", "spinloop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".agent", "spinloop", "status.json"), []byte(`{"state":"done"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got := WorkspaceDiff(root)
	if !strings.Contains(got, "main.go") || !strings.Contains(got, "func recap()") {
		t.Fatalf("diff missing landed change: %s", got)
	}
	for _, avoid := range []string{".env", "secret-value", ".agent/spinloop", "status.json"} {
		if strings.Contains(got, avoid) {
			t.Fatalf("diff leaked %q: %s", avoid, got)
		}
	}
}

func TestWorkspaceDiffEmptyWithoutGit(t *testing.T) {
	if got := WorkspaceDiff(t.TempDir()); got != "" {
		t.Fatalf("non-git workspace should have empty diff: %q", got)
	}
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Spinloop", "GIT_AUTHOR_EMAIL=spinloop@example.com", "GIT_COMMITTER_NAME=Spinloop", "GIT_COMMITTER_EMAIL=spinloop@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
