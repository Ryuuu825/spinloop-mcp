package renderer

import "testing"

func TestLooksLikeMarkdown(t *testing.T) {
	if !LooksLikeMarkdown("README.md", "hello") {
		t.Fatal("README.md should render as markdown")
	}
	if LooksLikeMarkdown("internal/sysmap/guide.go", "package sysmap") {
		t.Fatal("Go source should stay code")
	}
	src := "func LooksLikeMarkdown(path, text string) bool {\n\treturn strings.Contains(trim, \"```\")\n}\n"
	if LooksLikeMarkdown("internal/renderer/markdown.go", src) {
		t.Fatal("Go source that mentions markdown fences should stay code")
	}
}
