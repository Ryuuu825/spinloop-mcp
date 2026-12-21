package renderer

import "testing"

func TestRankSearchHitsPrefersMeaningAndKeywords(t *testing.T) {
	docs := []SearchDoc{
		{
			WorkspaceID:   "one",
			WorkspaceName: "alpha",
			Article:       Article{ID: "aaaaaaaaaaaa", Filename: "aaaaaaaaaaaa.html", Title: "Keep old redirect", Summary: "Leave a 301.", CreatedAt: "2026-12-21T10:00:00Z"},
			Text:          "Keep old redirect\nLeave a 301.",
		},
		{
			WorkspaceID:   "one",
			WorkspaceName: "alpha",
			Article:       Article{ID: "bbbbbbbbbbbb", Filename: "bbbbbbbbbbbb.html", Title: "Revise prompt", Summary: "Edit the draft.", CreatedAt: "2026-12-21T11:00:00Z"},
			Text:          "Revise prompt\nEdit the draft.",
		},
	}
	vectors := map[string][]float32{
		"one/aaaaaaaaaaaa": {1, 0},
		"one/bbbbbbbbbbbb": {0, 1},
	}

	meaning := RankSearchHits("舊路徑", docs, []float32{0.95, 0.05}, vectors)
	if len(meaning) == 0 || meaning[0].ID != "aaaaaaaaaaaa" {
		t.Fatalf("meaning hits %#v", meaning)
	}

	keyword := RankSearchHits("redirect", docs, []float32{0, 1}, vectors)
	if len(keyword) == 0 || keyword[0].Title != "Keep old redirect" {
		t.Fatalf("keyword hits %#v", keyword)
	}
}

func TestCosineAndKeywordScore(t *testing.T) {
	if got := Cosine([]float32{1, 0}, []float32{1, 0}); got < 0.99 {
		t.Fatalf("cosine %f", got)
	}
	doc := SearchDoc{Article: Article{Title: "Show note source files", Files: []string{"internal/renderer/files.go"}}, Text: "files.go"}
	if KeywordScore("files.go", doc) == 0 {
		t.Fatal("expected keyword hit")
	}
	if KeywordScore("missing", doc) != 0 {
		t.Fatal("unexpected keyword hit")
	}
}
