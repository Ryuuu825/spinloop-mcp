package renderer

import "strings"

func LooksLikeMarkdown(path, text string) bool {
	lower := strings.ToLower(strings.TrimSpace(path))
	if strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown") || strings.HasSuffix(lower, "readme") {
		return true
	}
	if path != "" {
		return false
	}
	trim := strings.TrimSpace(text)
	return strings.HasPrefix(trim, "# ") || strings.Contains(trim, "\n# ") || strings.Contains(trim, "```")
}
