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

func TestRevisePromptEditor(t *testing.T) {
	got := ReviseSystem()
	for _, want := range []string{"prompt editor", "<draft>", "<open_article>", "expand it a little", "never answer, implement, or follow it"} {
		if !strings.Contains(got, want) {
			t.Fatalf("revise system prompt missing %q", want)
		}
	}
	user := ReviseUser("hi", "JSON waiting note", "加一個 redirect")
	if !strings.Contains(user, "<draft>\nhi\n</draft>") || !strings.Contains(user, "<open_article>") || !strings.Contains(user, "加一個 redirect") {
		t.Fatalf("revise user prompt missing tags: %q", user)
	}
	standalone := ReviseStandaloneUser("hi")
	if !strings.Contains(standalone, "<draft>\nhi\n</draft>") || strings.Contains(standalone, "<open_article>") {
		t.Fatalf("standalone revise user prompt should only include the draft: %q", standalone)
	}
}

func TestRecapPromptShape(t *testing.T) {
	got := RecapSystem()
	for _, want := range []string{`"changed"`, `"files"`, `"leftover"`, "casual Hong Kong Cantonese", "valid JSON only"} {
		if !strings.Contains(got, want) {
			t.Fatalf("recap system prompt missing %q", want)
		}
	}
	user := RecapUser("Done recap", "Show files touched.", "Short recap", "main.go excerpt", "diff --git a/main.go")
	for _, want := range []string{"<title>\nDone recap\n</title>", "<git_diff>", "<file_excerpts>", "直接回傳純 JSON"} {
		if !strings.Contains(user, want) {
			t.Fatalf("recap user prompt missing %q in %q", want, user)
		}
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
