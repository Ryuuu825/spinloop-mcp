package sysmap

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxSourceFiles     = 80
	maxSourceFileBytes = 48 << 10
	maxChunkRunes      = 1400
	maxFileExcerpt     = 8000
	maxAskChunks       = 1200
)

func skipMapDir(name string) bool {
	switch name {
	case ".git", "bin", ".agent", "node_modules", "vendor", "dist", "build", ".idea", ".vscode":
		return true
	}
	return strings.HasPrefix(name, ".verify")
}

func skipMapFile(rel string) bool {
	base := strings.ToLower(filepath.Base(rel))
	switch base {
	case ".env", "credentials.json", "id_rsa", "id_ed25519", "embeddings.json":
		return true
	}
	if strings.Contains(base, "secret") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
		return true
	}
	if strings.HasSuffix(base, "_test.go") {
		return true
	}
	return !readableMapFile(base)
}

func readableMapFile(base string) bool {
	switch base {
	case "makefile", "go.mod", "dockerfile", "readme", "license":
		return true
	}
	if strings.Contains(base, ".min.") {
		return false
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".go", ".md", ".html", ".css", ".js", ".ts", ".tsx", ".jsx", ".json", ".yml", ".yaml", ".toml", ".txt", ".py", ".rs", ".java", ".kt", ".rb", ".php", ".sh", ".sql":
		return true
	}
	return false
}

func listSourceFiles(root string) []string {
	if root == "" {
		return nil
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && skipMapDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if skipMapFile(rel) {
			return nil
		}
		files = append(files, rel)
		if len(files) >= maxSourceFiles {
			return filepath.SkipAll
		}
		return nil
	})
	return files
}

func readSourceFile(root, rel string) string {
	path := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(raw) {
		return ""
	}
	if len(raw) > maxSourceFileBytes {
		raw = raw[:maxSourceFileBytes]
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

func clipChunk(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= maxChunkRunes {
		return text
	}
	return string([]rune(text)[:maxChunkRunes]) + "\n…"
}

func firstUsefulLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "package ") || strings.HasPrefix(line, "import ") {
			continue
		}
		return clipRunes(line, 140)
	}
	return clipRunes(strings.TrimSpace(text), 140)
}

func fileLead(text string) string {
	var comments []string
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			if len(comments) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(trim, "//") {
			comments = append(comments, strings.TrimSpace(strings.TrimPrefix(trim, "//")))
			continue
		}
		if strings.HasPrefix(trim, "#") && !strings.HasPrefix(trim, "#include") {
			comments = append(comments, strings.TrimSpace(strings.TrimPrefix(trim, "#")))
			continue
		}
		break
	}
	if lead := strings.TrimSpace(strings.Join(comments, " ")); lead != "" {
		return clipRunes(lead, 220)
	}
	return firstUsefulLine(text)
}
