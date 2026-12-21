package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Workspace struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Name string `json:"name"`
}

var registryMu sync.Mutex

func RegistryPath() string {
	if custom := strings.TrimSpace(os.Getenv("SPINLOOP_WORKSPACES")); custom != "" {
		return custom
	}
	return filepath.Join(filepath.Dir(UserFile()), "workspaces.json")
}

func WorkspaceID(path string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(path)))
	return hex.EncodeToString(sum[:6])
}

func RegisterWorkspace(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	abs = filepath.Clean(abs)

	registryMu.Lock()
	defer registryMu.Unlock()

	list, err := readRegistry()
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.Path == abs {
			return nil
		}
	}
	list = append(list, Workspace{ID: WorkspaceID(abs), Path: abs})
	return writeRegistry(list)
}

func ListWorkspaces() ([]Workspace, error) {
	registryMu.Lock()
	defer registryMu.Unlock()

	list, err := readRegistry()
	if err != nil {
		return nil, err
	}
	kept := make([]Workspace, 0, len(list))
	for _, item := range list {
		info, err := os.Stat(item.Path)
		if err != nil || !info.IsDir() {
			continue
		}
		item.ID = WorkspaceID(item.Path)
		item.Name = workspaceName(item.Path, list)
		kept = append(kept, item)
	}
	return kept, nil
}

func FindWorkspace(id string) (Workspace, bool) {
	list, err := ListWorkspaces()
	if err != nil {
		return Workspace{}, false
	}
	for _, item := range list {
		if item.ID == id {
			return item, true
		}
	}
	return Workspace{}, false
}

func workspaceName(path string, list []Workspace) string {
	base := filepath.Base(path)
	dupes := 0
	for _, item := range list {
		if filepath.Base(item.Path) == base {
			dupes++
		}
	}
	if dupes > 1 {
		return filepath.Base(filepath.Dir(path)) + "/" + base
	}
	return base
}

func readRegistry() ([]Workspace, error) {
	raw, err := os.ReadFile(RegistryPath())
	if err != nil {
		if os.IsNotExist(err) {
			return []Workspace{}, nil
		}
		return nil, err
	}
	var list []Workspace
	if err := json.Unmarshal(raw, &list); err != nil {
		return []Workspace{}, nil
	}
	if list == nil {
		return []Workspace{}, nil
	}
	return list, nil
}

func writeRegistry(list []Workspace) error {
	path := RegistryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}
