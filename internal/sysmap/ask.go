package sysmap

import (
	"sort"
	"strings"
	"unicode"

	"spinloop-mcp/internal/renderer"
)

const askHitLimit = 6
const askPinnedLimit = 12

type Hit struct {
	Node  Node    `json:"node"`
	Score float64 `json:"score"`
}

func RankAskHits(question string, nodes []Node, queryVec []float32, vectors map[string][]float32) []Hit {
	pinned := mentionedFiles(question, nodes)
	hits := make([]Hit, 0, len(nodes))
	for _, node := range nodes {
		score := 0.0
		if vec, ok := vectors[node.ID]; ok {
			score = renderer.Cosine(queryVec, vec)
		}
		if keywordAskScore(question, node) > 0 {
			score += 1.2
		}
		if (node.Kind == "func" || node.Kind == "decl") && strings.Contains(strings.ToLower(question), strings.ToLower(node.Name)) && len(node.Name) >= 4 {
			score += 0.6
		}
		if strings.HasSuffix(node.File, ".go") {
			score += 0.08
		}
		if pinned[node.File] {
			score += 3
			if node.Kind == "file" {
				score += 1
			}
		}
		if score < 0.22 {
			continue
		}
		hits = append(hits, Hit{Node: node, Score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].Node.ID < hits[j].Node.ID
		}
		return hits[i].Score > hits[j].Score
	})
	limit := askHitLimit
	if len(pinned) > 0 {
		limit = askPinnedLimit
		hits = preferPinnedHits(hits, pinned)
	} else {
		hits = keepRelatedAskHits(question, hits)
	}
	hits = dropWeakAskHits(hits)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func mentionedFiles(question string, nodes []Node) map[string]bool {
	q := strings.ToLower(question)
	norm := normalizeAsk(question)
	out := map[string]bool{}
	for _, node := range nodes {
		file := strings.ToLower(node.File)
		if file == "" {
			continue
		}
		base := file
		if i := strings.LastIndex(file, "/"); i >= 0 {
			base = file[i+1:]
		}
		if strings.Contains(q, file) || strings.Contains(norm, normalizeAsk(file)) || strings.Contains(q, base) {
			out[node.File] = true
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, node := range nodes {
		file := strings.ToLower(node.File)
		if file == "" {
			continue
		}
		base := file
		if i := strings.LastIndex(file, "/"); i >= 0 {
			base = file[i+1:]
		}
		stem := strings.TrimSuffix(base, filepathExt(base))
		if len(stem) >= 4 && hasAskWord(norm, stem) {
			out[node.File] = true
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, node := range nodes {
		dir := node.File
		if i := strings.LastIndex(dir, "/"); i >= 0 {
			dir = dir[:i]
		} else {
			continue
		}
		pkg := dir
		if i := strings.LastIndex(dir, "/"); i >= 0 {
			pkg = dir[i+1:]
		}
		if len(pkg) >= 4 && (strings.Contains(q, dir) || strings.Contains(norm, pkg)) {
			out[node.File] = true
		}
	}
	return out
}

func filepathExt(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}

func preferPinnedHits(hits []Hit, pinned map[string]bool) []Hit {
	var first []Hit
	seenFile := map[string]bool{}
	for _, hit := range hits {
		if pinned[hit.Node.File] && hit.Node.Kind == "file" && !seenFile[hit.Node.File] {
			first = append(first, hit)
			seenFile[hit.Node.File] = true
		}
	}
	for _, hit := range hits {
		if pinned[hit.Node.File] && hit.Node.Kind != "file" {
			first = append(first, hit)
		}
	}
	return first
}

func keepRelatedAskHits(question string, hits []Hit) []Hit {
	namedFiles := map[string]bool{}
	for _, hit := range hits {
		if namedAskHit(question, hit.Node) {
			namedFiles[hit.Node.File] = true
		}
	}
	if len(namedFiles) == 0 {
		return hits
	}
	out := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		if namedFiles[hit.Node.File] {
			out = append(out, hit)
		}
	}
	return out
}

func namedAskHit(question string, node Node) bool {
	name := normalizeAsk(node.Name)
	file := normalizeAsk(node.File)
	for _, word := range distinctiveAskWords(question) {
		if name == word || strings.Contains(name, word) || strings.Contains(file, word) {
			return true
		}
	}
	return false
}

func distinctiveAskWords(question string) []string {
	var words []string
	for _, word := range strings.Fields(normalizeAsk(question)) {
		if len([]rune(word)) < 3 || askStopWord(word) || genericAskPathWord(word) {
			continue
		}
		words = append(words, word)
	}
	return words
}

func dropWeakAskHits(hits []Hit) []Hit {
	if len(hits) == 0 {
		return hits
	}
	floor := hits[0].Score * 0.62
	out := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		if hit.Score+0.0001 >= floor {
			out = append(out, hit)
		}
	}
	return out
}

func keywordAskScore(question string, node Node) float64 {
	q := normalizeAsk(question)
	if q == "" {
		return 0
	}
	hay := normalizeAsk(strings.Join([]string{node.File, node.Name, node.Signature, node.Summary, node.Excerpt, node.Text}, " "))
	if strings.Contains(hay, q) {
		return 0.99
	}
	name := normalizeAsk(node.Name)
	file := normalizeAsk(node.File)
	hits := 0
	named := false
	for _, word := range strings.Fields(q) {
		if len([]rune(word)) < 3 || askStopWord(word) {
			continue
		}
		if genericAskPathWord(word) {
			if hasAskWord(hay, word) {
				hits++
			}
			continue
		}
		if name == word || strings.Contains(name, word) || strings.Contains(file, word) {
			named = true
			hits++
			continue
		}
		if hasAskWord(hay, word) {
			hits++
		}
	}
	if hits == 0 {
		return 0
	}
	score := 0.4 + float64(hits)*0.1
	if named {
		score += 0.4
	}
	return score
}

func hasAskWord(hay, word string) bool {
	for _, part := range strings.Fields(hay) {
		if part == word {
			return true
		}
	}
	return false
}

func askStopWord(word string) bool {
	switch word {
	case "how", "does", "what", "when", "where", "why", "the", "and", "for", "with", "from", "this", "that", "into", "file", "files", "explain", "about":
		return true
	default:
		return false
	}
}

func genericAskPathWord(word string) bool {
	switch word {
	case "internal", "cmd", "pkg", "src", "app":
		return true
	default:
		return false
	}
}

func AskContext(hits []Hit) string {
	var b strings.Builder
	for _, hit := range hits {
		b.WriteString("<node>\n")
		b.WriteString(hit.Node.Kind)
		b.WriteString(" ")
		b.WriteString(hit.Node.File)
		if hit.Node.Kind == "func" || hit.Node.Kind == "decl" {
			b.WriteString(" ")
			b.WriteString(hit.Node.Name)
		}
		b.WriteString("\n")
		if hit.Node.Signature != "" {
			b.WriteString(hit.Node.Signature)
			b.WriteString("\n")
		}
		b.WriteString(hit.Node.Summary)
		b.WriteString("\n")
		if hit.Node.Excerpt != "" {
			b.WriteString(hit.Node.Excerpt)
			b.WriteString("\n")
		}
		b.WriteString("</node>\n")
	}
	return strings.TrimSpace(b.String())
}

func AskSystem() string {
	return `You teach how this workspace works.

Use only the provided source excerpts. Keep file names, function names, and identifiers in English.
Answer in the same language as the question. If the question is English, answer in clear English.
Write the answer in Markdown. Use headings, lists, and inline code where they help.
Put source code in fenced code blocks with the language name.
Cite the files you used. If the excerpts do not contain the answer, say what is missing.
Teach one idea at a time, with enough detail that a reader can follow the code.`
}

func AskUser(question, context string) string {
	return "<question>\n" + strings.TrimSpace(question) + "\n</question>\n\n<source>\n" + strings.TrimSpace(context) + "\n</source>\n\nTeach from these excerpts only."
}

func FallbackAnswer(hits []Hit) string {
	if len(hits) == 0 {
		return "The map did not find a matching file or function."
	}
	var b strings.Builder
	b.WriteString("## Closest map notes\n\n")
	for _, hit := range hits {
		b.WriteString("- `")
		b.WriteString(hit.Node.File)
		if hit.Node.Kind == "func" || hit.Node.Kind == "decl" {
			b.WriteString("` · `")
			b.WriteString(hit.Node.Name)
		}
		b.WriteString("`")
		if hit.Node.Summary != "" {
			b.WriteString(" — ")
			b.WriteString(hit.Node.Summary)
		}
		b.WriteString("\n")
		if hit.Node.Excerpt != "" {
			lang := excerptLang(hit.Node.File)
			b.WriteString("\n```")
			b.WriteString(lang)
			b.WriteString("\n")
			b.WriteString(clipRunes(hit.Node.Excerpt, 1200))
			b.WriteString("\n```\n\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func excerptLang(path string) string {
	switch {
	case strings.HasSuffix(path, ".go"):
		return "go"
	case strings.HasSuffix(path, ".md"):
		return "md"
	case strings.HasSuffix(path, ".html"):
		return "html"
	case strings.HasSuffix(path, ".css"):
		return "css"
	case strings.HasSuffix(path, ".js"):
		return "js"
	case strings.HasSuffix(path, ".py"):
		return "py"
	case strings.HasSuffix(path, ".json"):
		return "json"
	default:
		return ""
	}
}

func normalizeAsk(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) || r == '/' || r == '.' || r == '_' {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
