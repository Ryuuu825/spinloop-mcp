package renderer

import (
	"encoding/json"
	"fmt"
	"strings"
)

func ParseRecap(raw string) (Recap, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return Recap{}, fmt.Errorf("recap json missing")
	}
	var recap Recap
	if err := json.Unmarshal([]byte(raw[start:end+1]), &recap); err != nil {
		return Recap{}, err
	}
	recap.Changed = clipLines(recap.Changed, 6, 180)
	recap.Files = cleanArticleFiles(recap.Files)
	recap.Leftover = clipText(recap.Leftover, 220)
	if len(recap.Changed) == 0 && len(recap.Files) == 0 && recap.Leftover == "" {
		return Recap{}, fmt.Errorf("recap empty")
	}
	return recap, nil
}

func RecapSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"changed": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"files": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"leftover": map[string]any{"type": "string"},
		},
		"required": []string{"changed", "files", "leftover"},
	}
}
