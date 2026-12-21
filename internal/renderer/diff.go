package renderer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxDiffBytes     = 12 << 10
	maxUntrackedRead = 4 << 10
	maxUntrackedShow = 6
)

func WorkspaceDiff(workspace string) string {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return ""
	}
	var b strings.Builder
	if out := gitOutput(root, "status", "--porcelain"); out != "" {
		b.WriteString("status:\n")
		b.WriteString(out)
		b.WriteString("\n\n")
	}
	if out := gitOutput(root, "diff", "--stat", "HEAD"); out != "" {
		b.WriteString("diff --stat:\n")
		b.WriteString(out)
		b.WriteString("\n\n")
	}
	if out := gitOutput(root, "diff", "HEAD"); out != "" {
		b.WriteString("diff:\n")
		b.WriteString(clipDiff(out, maxDiffBytes))
		b.WriteString("\n\n")
	}
	if extra := untrackedExcerpts(root); extra != "" {
		b.WriteString("untracked:\n")
		b.WriteString(extra)
	}
	return strings.TrimSpace(b.String())
}

func gitOutput(root string, args ...string) string {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	return filterSecretDiff(strings.TrimSpace(string(raw)))
}

func untrackedExcerpts(root string) string {
	status := gitOutput(root, "status", "--porcelain")
	if status == "" {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, line := range strings.Split(status, "\n") {
		if count >= maxUntrackedShow {
			break
		}
		if !strings.HasPrefix(line, "?? ") {
			continue
		}
		rel := strings.TrimSpace(strings.TrimPrefix(line, "?? "))
		if rel == "" || skipDiffPath(rel) {
			continue
		}
		path, err := safeJoin(root, rel)
		if err != nil {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			b.WriteString(rel)
			b.WriteString("\n")
			count++
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(data) {
			continue
		}
		if len(data) > maxUntrackedRead {
			data = data[:maxUntrackedRead]
		}
		b.WriteString("--- ")
		b.WriteString(filepath.ToSlash(rel))
		b.WriteString(" ---\n")
		b.WriteString(strings.TrimSpace(string(data)))
		b.WriteString("\n\n")
		count++
	}
	return strings.TrimSpace(b.String())
}

func filterSecretDiff(text string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	skip := false
	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			skip = secretDiffHeader(line)
		}
		if skip {
			continue
		}
		if secretPathLine(line) {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func secretDiffHeader(line string) bool {
	fields := strings.Fields(line)
	for _, field := range fields {
		field = strings.TrimPrefix(field, "a/")
		field = strings.TrimPrefix(field, "b/")
		if skipDiffPath(field) {
			return true
		}
	}
	return false
}

func secretPathLine(line string) bool {
	trim := strings.TrimSpace(line)
	trim = strings.TrimPrefix(trim, "?? ")
	trim = strings.TrimPrefix(trim, "A ")
	trim = strings.TrimPrefix(trim, "M ")
	trim = strings.TrimPrefix(trim, "D ")
	if strings.Contains(trim, " | ") {
		path := strings.TrimSpace(strings.SplitN(trim, " | ", 2)[0])
		return skipDiffPath(path)
	}
	if trim == "" || strings.Contains(trim, " ") {
		return false
	}
	return skipDiffPath(trim)
}

func skipDiffPath(path string) bool {
	path = strings.TrimSpace(strings.Trim(path, `"`))
	path = filepath.ToSlash(path)
	if path == "" {
		return false
	}
	if skipSecret(path) {
		return true
	}
	return path == ".agent" || strings.HasPrefix(path, ".agent/")
}

func clipDiff(text string, max int) string {
	if len(text) <= max {
		return text
	}
	return text[:max] + "\n..."
}
