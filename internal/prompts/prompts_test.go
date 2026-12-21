package prompts

import (
	"strings"
	"testing"
)

func TestUserPromptTags(t *testing.T) {
	got := User("Redirect", "Keep the old path.", "main.go: keep redirect")
	for _, want := range []string{
		"<title>\nRedirect\n</title>",
		"<summary>\nKeep the old path.\n</summary>",
		"<file_excerpts>\nmain.go: keep redirect\n</file_excerpts>",
		"用輕鬆的香港廣東話",
		"直接回傳純 JSON",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("user prompt missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "HTML") {
		t.Fatal("user prompt still asks for HTML")
	}
	plain := User("Redirect", "Keep the old path.", "")
	if strings.Contains(plain, "<file_excerpts>") {
		t.Fatal("empty excerpts should omit the file tag")
	}
}

func TestSystemNoteShape(t *testing.T) {
	got := System()
	for _, want := range []string{`"what"`, `"mermaid"`, `"why"`, `"warnings"`, "casual Hong Kong Cantonese", "valid JSON only"} {
		if !strings.Contains(got, want) {
			t.Fatalf("system prompt missing %q", want)
		}
	}
}
