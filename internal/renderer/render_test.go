package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderAllStyles(t *testing.T) {
	for _, style := range Styles {
		payload, title, err := SamplePayload(style)
		if err != nil {
			t.Fatalf("%s sample: %v", style, err)
		}
		html, err := RenderToy(style, title, "sample summary", payload)
		if err != nil {
			t.Fatalf("%s render: %v", style, err)
		}
		text := string(html)
		if !strings.Contains(text, "<!DOCTYPE html>") {
			t.Fatalf("%s missing doctype", style)
		}
		if !strings.Contains(text, title) {
			t.Fatalf("%s missing title", style)
		}
		if !strings.Contains(text, "Pico CSS") {
			t.Fatalf("%s missing embedded Pico CSS", style)
		}
	}
}

func TestArchiveWrite(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	payload, title, err := SamplePayload(StyleFlipCards)
	if err != nil {
		t.Fatal(err)
	}
	html, err := RenderToy(StyleFlipCards, title, "sample summary", payload)
	if err != nil {
		t.Fatal(err)
	}
	article, err := archive.WriteToy(workspace, StyleFlipCards, title, "sample summary", html)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(Dir(workspace), article.Filename)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(Dir(workspace), "index.html")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), article.Filename) != 1 {
		t.Fatalf("manifest duplicated %s: %s", article.Filename, raw)
	}
}

func TestParseConveyorAliases(t *testing.T) {
	raw := `{"title":"Port fallback","packet":"request","steps":[{"name":"Bind port","description":"Try 7432 first"},{"name":"Port busy","description":"Listen on the next port"},{"name":"Serve catalog","description":"Return the live URL"}]}`
	payload, title, err := Parse(StyleConveyor, raw, "fallback")
	if err != nil {
		t.Fatal(err)
	}
	data := payload.(Conveyor)
	if title != "Port fallback" || data.PacketLabel != "request" || len(data.Stations) != 3 {
		t.Fatalf("%+v", data)
	}
}

func TestExtractJSON(t *testing.T) {
	got := ExtractJSON("```json\n{\"title\":\"x\"}\n```")
	if got != `{"title":"x"}` {
		t.Fatalf("got %q", got)
	}
}

func TestEmptyManifestIsArray(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	if err := archive.EnsureCatalog(workspace); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(Dir(workspace), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("manifest %q", raw)
	}
}

func TestStatusVisibleOnCatalog(t *testing.T) {
	workspace := t.TempDir()
	archive := &Archive{}
	if err := archive.SetStatus(workspace, Status{
		State: "error",
		Title: "Tool call test",
		Error: "missing x-opencode-session",
	}); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(Dir(workspace), "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, "Could not generate Tool call test") {
		t.Fatalf("missing error banner: %s", text)
	}
	if !strings.Contains(text, "missing x-opencode-session") {
		t.Fatalf("missing error text: %s", text)
	}
}
