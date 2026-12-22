package sysmap

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

func workspaceBrief(root string) string {
	if lead := readmeLead(root); lead != "" {
		return lead
	}
	if lead := moduleLead(root); lead != "" {
		return lead
	}
	if root == "" {
		return "No workspace is open."
	}
	return workspaceName(root) + " workspace."
}

func workspaceStart(root string) string {
	var parts []string
	for _, rel := range listSourceFiles(root) {
		base := filepath.Base(rel)
		if base == "main.go" || strings.HasPrefix(rel, "cmd/") && strings.HasSuffix(rel, ".go") {
			parts = append(parts, rel)
		}
		if len(parts) == 4 {
			break
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Makefile")); err == nil {
		parts = append(parts, "Makefile")
	}
	if raw, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil && strings.Contains(string(raw), "\"scripts\"") {
		parts = append(parts, "package.json scripts")
	}
	if len(parts) == 0 {
		return workspaceHow(root)
	}
	return "Start from " + strings.Join(parts, ", ") + "."
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func Workspace5W1H(root string) QA {
	name := workspaceName(root)
	what := readmeLead(root)
	if what == "" {
		what = moduleLead(root)
	}
	if what == "" {
		what = name + " workspace."
	}
	return QA{
		Who:   "People working in the " + name + " workspace.",
		What:  what,
		When:  workspaceWhen(root),
		Where: root,
		Why:   workspaceWhy(root, what),
		How:   workspaceHow(root),
	}
}

func WorkspaceChange5W1H(root string) QA {
	name := workspaceName(root)
	files := changedFiles(root)
	if len(files) == 0 {
		return QA{
			Who:   "Whoever last changed " + name + ".",
			What:  "No uncommitted changes in this workspace.",
			When:  workspaceWhen(root),
			Where: root,
			Why:   "The working tree matches the last commit, or this folder is not a git repo.",
			How:   "Open Map again after the next edit to see the new change 5W1H.",
		}
	}
	shown := files
	if len(shown) > 8 {
		shown = shown[:8]
	}
	return QA{
		Who:   "The current editor of " + name + ".",
		What:  "Uncommitted work in " + strings.Join(shown, ", ") + ".",
		When:  "Right now, before the next commit.",
		Where: root,
		Why:   "These files are the live change set for this workspace.",
		How:   changeHow(root, files),
	}
}

func workspaceName(root string) string {
	if root == "" {
		return "current"
	}
	return filepath.Base(root)
}

func readmeLead(root string) string {
	for _, name := range []string{"README.md", "README"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if text == "" {
			continue
		}
		lines := strings.Split(text, "\n")
		var parts []string
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || readmeBanner(line) {
				if len(parts) > 0 {
					break
				}
				continue
			}
			parts = append(parts, line)
			if len(strings.Join(parts, " ")) > 220 {
				break
			}
		}
		if lead := strings.TrimSpace(strings.Join(parts, " ")); lead != "" {
			return clipRunes(lead, 240)
		}
	}
	return ""
}

func readmeBanner(line string) bool {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "licensed under") || strings.Contains(lower, "release notes") {
		return true
	}
	if strings.HasPrefix(line, "[![") {
		return true
	}
	if len(line) >= 5 && line[0] >= '0' && line[0] <= '9' && strings.Contains(line[:5], ".") {
		return true
	}
	return false
}

func moduleLead(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return "Go module " + strings.TrimSpace(strings.TrimPrefix(line, "module ")) + "."
		}
	}
	return ""
}

func workspaceWhen(root string) string {
	if stamp := gitOutput(root, "log", "-1", "--format=%cd", "--date=short"); stamp != "" {
		return "Last commit " + stamp + ", and while this workspace is open in Spinloop."
	}
	return "While this workspace is open in Spinloop."
}

func workspaceWhy(root, what string) string {
	if strings.Contains(strings.ToLower(what), "mcp") {
		return "This workspace is the project Spinloop is explaining and mapping."
	}
	return "Map uses this workspace so the 5W1H matches the code on disk."
}

func workspaceHow(root string) string {
	var parts []string
	if _, err := os.Stat(filepath.Join(root, "Makefile")); err == nil {
		parts = append(parts, "Makefile")
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
		parts = append(parts, "Go modules")
	}
	if _, err := os.Stat(filepath.Join(root, "package.json")); err == nil {
		parts = append(parts, "package.json")
	}
	entries := topEntries(root)
	if len(entries) > 0 {
		parts = append(parts, "top-level "+strings.Join(entries, ", "))
	}
	if len(parts) == 0 {
		return "Read the workspace files and follow the map below."
	}
	return "Start from " + strings.Join(parts, "; ") + "."
}

func changeHow(root string, files []string) string {
	stat := gitOutput(root, "diff", "--stat", "HEAD")
	if stat == "" {
		return "Git status lists " + strings.Join(files, ", ") + "."
	}
	return clipRunes(strings.Join(strings.Fields(stat), " "), 240)
}

func changedFiles(root string) []string {
	out := gitOutputRaw(root, "status", "--porcelain")
	if out == "" {
		return nil
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 4 {
			continue
		}
		path := strings.TrimSpace(line[3:])
		if i := strings.Index(path, " -> "); i >= 0 {
			path = strings.TrimSpace(path[i+4:])
		}
		if path == "" || strings.HasPrefix(path, ".agent/") {
			continue
		}
		files = append(files, path)
	}
	return files
}

func topEntries(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == "bin" || name == "node_modules" || name == "vendor" {
			continue
		}
		names = append(names, name)
		if len(names) == 6 {
			break
		}
	}
	return names
}

func gitOutput(root string, args ...string) string {
	return strings.TrimSpace(gitOutputRaw(root, args...))
}

func gitOutputRaw(root string, args ...string) string {
	if root == "" {
		return ""
	}
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(raw)
}

func clipRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}
