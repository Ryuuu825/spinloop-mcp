package prompts

import (
	"strings"
	"testing"
)

func TestSystemNoteShape(t *testing.T) {
	got := System()
	for _, want := range []string{`"what"`, `"mermaid"`, `"why"`, `"warnings"`, "casual Hong Kong Cantonese", "valid JSON only"} {
		if !strings.Contains(got, want) {
			t.Fatalf("system prompt missing %q", want)
		}
	}
}
