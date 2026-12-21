package renderer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxContextFiles     = 6
	maxContextFileBytes = 8 << 10
	maxContextTotal     = 24 << 10
)

func ReadContextFiles(workspace string, files []string) string {
	excerpts, _ := ReadContext(workspace, files)
	return excerpts
}

func ReadContext(workspace string, files []string) (string, []string) {
	if len(files) == 0 {
		return "", nil
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", nil
	}

	var b strings.Builder
	used := 0
	count := 0
	kept := make([]string, 0, len(files))
	seen := map[string]bool{}
	for _, raw := range files {
		if count >= maxContextFiles || used >= maxContextTotal {
			break
		}
		rel := strings.TrimSpace(raw)
		if rel == "" || skipSecret(rel) {
			continue
		}
		path, err := safeJoin(root, rel)
		if err != nil {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(data) {
			continue
		}
		if len(data) > maxContextFileBytes {
			data = data[:maxContextFileBytes]
		}
		remain := maxContextTotal - used
		if len(data) > remain {
			data = data[:remain]
		}
		shown := filepath.ToSlash(rel)
		if filepath.IsAbs(rel) {
			if relToRoot, relErr := filepath.Rel(root, path); relErr == nil {
				shown = filepath.ToSlash(relToRoot)
			}
		}
		fmt.Fprintf(&b, "--- %s ---\n%s\n\n", shown, strings.TrimSpace(string(data)))
		used += len(data)
		count++
		if !seen[shown] {
			kept = append(kept, shown)
			seen[shown] = true
		}
	}
	return strings.TrimSpace(b.String()), kept
}

func safeJoin(root, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		rel = strings.TrimPrefix(rel, root)
		rel = strings.TrimPrefix(rel, string(os.PathSeparator))
	}
	clean := filepath.Clean(rel)
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("path escapes workspace")
	}
	path := filepath.Join(root, clean)
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	relToRoot, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(relToRoot, "..") {
		return "", fmt.Errorf("path escapes workspace")
	}
	return abs, nil
}

func skipSecret(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case ".env", "credentials.json", "id_rsa", "id_ed25519":
		return true
	}
	return strings.Contains(base, "secret") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key")
}
