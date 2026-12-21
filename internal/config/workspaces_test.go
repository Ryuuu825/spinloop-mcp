package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegisterAndListWorkspaces(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINLOOP_WORKSPACES", filepath.Join(dir, "workspaces.json"))

	one := filepath.Join(dir, "alpha")
	two := filepath.Join(dir, "beta")
	if err := os.Mkdir(one, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(two, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RegisterWorkspace(one); err != nil {
		t.Fatal(err)
	}
	if err := RegisterWorkspace(one); err != nil {
		t.Fatal(err)
	}
	if err := RegisterWorkspace(two); err != nil {
		t.Fatal(err)
	}

	list, err := ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d workspaces", len(list))
	}
	if list[0].Name != "alpha" || list[1].Name != "beta" {
		t.Fatalf("names %#v", list)
	}
	found, ok := FindWorkspace(WorkspaceID(one))
	if !ok || found.Path != one {
		t.Fatalf("find %#v %v", found, ok)
	}
}
