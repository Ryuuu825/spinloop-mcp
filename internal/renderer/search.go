package renderer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const (
	embedIndexFile  = "embeddings.json"
	maxSearchBody   = 2400
	searchHitLimit  = 12
	searchMinScore  = 0.28
	keywordHitScore = 0.99
)

type EmbedItem struct {
	Hash   string    `json:"hash"`
	Vector []float32 `json:"vector"`
}

type EmbedIndex struct {
	Model string               `json:"model"`
	Items map[string]EmbedItem `json:"items"`
}

type SearchDoc struct {
	WorkspaceID   string
	WorkspaceName string
	WorkspacePath string
	Article       Article
	Text          string
	Hash          string
}

type SearchHit struct {
	WorkspaceID   string  `json:"workspace_id"`
	WorkspaceName string  `json:"workspace_name"`
	ID            string  `json:"id"`
	Filename      string  `json:"filename"`
	Title         string  `json:"title"`
	Summary       string  `json:"summary"`
	Style         string  `json:"style"`
	CreatedAt     string  `json:"created_at"`
	Score         float64 `json:"score"`
}

func SearchDocument(workspaceName string, article Article, body string) string {
	var b strings.Builder
	writeSearchPart(&b, article.Title)
	writeSearchPart(&b, article.Summary)
	writeSearchPart(&b, workspaceName)
	if len(article.Files) > 0 {
		writeSearchPart(&b, strings.Join(article.Files, " "))
	}
	writeSearchPart(&b, clipSearchBody(body))
	return strings.TrimSpace(b.String())
}

func DocumentHash(model, text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(model) + "\n" + strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])
}

func LoadEmbedIndex(dir string) EmbedIndex {
	empty := EmbedIndex{Items: map[string]EmbedItem{}}
	raw, err := os.ReadFile(filepath.Join(dir, embedIndexFile))
	if err != nil {
		return empty
	}
	var index EmbedIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		return empty
	}
	if index.Items == nil {
		index.Items = map[string]EmbedItem{}
	}
	return index
}

func SaveEmbedIndex(dir string, index EmbedIndex) error {
	if index.Items == nil {
		index.Items = map[string]EmbedItem{}
	}
	raw, err := json.Marshal(index)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, embedIndexFile), raw)
}

func CollectSearchDocs(groups []WorkspaceGroup) []SearchDoc {
	docs := make([]SearchDoc, 0)
	for _, group := range groups {
		dir := Dir(group.Path)
		if group.Path == "" {
			continue
		}
		for _, article := range group.Articles {
			text := SearchDocument(group.Name, article, articleSearchBody(dir, article))
			docs = append(docs, SearchDoc{
				WorkspaceID:   group.ID,
				WorkspaceName: group.Name,
				WorkspacePath: group.Path,
				Article:       article,
				Text:          text,
			})
		}
	}
	return docs
}

func KeywordScore(query string, doc SearchDoc) float64 {
	q := normalizeSearch(query)
	if q == "" {
		return 0
	}
	hay := normalizeSearch(strings.Join([]string{
		doc.Article.Title,
		doc.Article.Summary,
		doc.WorkspaceName,
		strings.Join(doc.Article.Files, " "),
		doc.Text,
	}, " "))
	if strings.Contains(hay, q) {
		return keywordHitScore
	}
	return 0
}

func Cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		av := float64(a[i])
		bv := float64(b[i])
		dot += av * bv
		na += av * av
		nb += bv * bv
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func RankSearchHits(query string, docs []SearchDoc, queryVec []float32, vectors map[string][]float32) []SearchHit {
	hits := make([]SearchHit, 0, len(docs))
	for _, doc := range docs {
		key := doc.WorkspaceID + "/" + articleKey(doc.Article)
		score := 0.0
		if vec, ok := vectors[key]; ok {
			score = Cosine(queryVec, vec)
		}
		if KeywordScore(query, doc) > 0 {
			score += 1.2
		}
		if score < searchMinScore {
			continue
		}
		hits = append(hits, SearchHit{
			WorkspaceID:   doc.WorkspaceID,
			WorkspaceName: doc.WorkspaceName,
			ID:            doc.Article.ID,
			Filename:      doc.Article.Filename,
			Title:         doc.Article.Title,
			Summary:       doc.Article.Summary,
			Style:         doc.Article.Style,
			CreatedAt:     doc.Article.CreatedAt,
			Score:         score,
		})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].CreatedAt > hits[j].CreatedAt
		}
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > searchHitLimit {
		hits = hits[:searchHitLimit]
	}
	return hits
}

func articleKey(article Article) string {
	if article.ID != "" {
		return article.ID
	}
	return article.Filename
}

func articleSearchBody(dir string, article Article) string {
	name := article.Filename
	if name == "" && article.ID != "" {
		name = article.ID + ".html"
	}
	if name == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	page := string(raw)
	body := page
	if start := strings.Index(page, `<article class="explain">`); start >= 0 {
		body = page[start:]
		if end := strings.Index(body, "</article>"); end >= 0 {
			body = body[:end]
		}
	}
	return strings.TrimSpace(stripTags(body))
}

func writeSearchPart(b *strings.Builder, part string) {
	part = strings.TrimSpace(part)
	if part == "" {
		return
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString(part)
}

func clipSearchBody(body string) string {
	body = strings.Join(strings.Fields(strings.TrimSpace(body)), " ")
	runes := []rune(body)
	if len(runes) <= maxSearchBody {
		return body
	}
	return string(runes[:maxSearchBody])
}

func normalizeSearch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsSpace(r) {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
