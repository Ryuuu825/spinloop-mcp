package sysmap

type QA struct {
	Who   string `json:"who"`
	What  string `json:"what"`
	When  string `json:"when"`
	Where string `json:"where"`
	Why   string `json:"why"`
	How   string `json:"how"`
}

type FileGuide struct {
	Path      string   `json:"path"`
	Role      string   `json:"role"`
	Reads     []string `json:"reads"`
	Writes    []string `json:"writes"`
	Algorithm string   `json:"algorithm"`
	Excerpt   string   `json:"excerpt,omitempty"`
}

func System5W1H() QA {
	return Workspace5W1H("")
}

func Change5W1H() QA {
	return WorkspaceChange5W1H("")
}

func FileGuides() []FileGuide {
	return []FileGuide{
		{Path: "cmd/spinloop/main.go", Role: "Starts MCP, HTTP, article generation, and the done recap.", Reads: []string{"config", "llm", "renderer", "server"}, Writes: []string{"catalog status", "articles", "recap"}, Algorithm: "Tool call → bind workspace → background generate or recap."},
		{Path: "internal/server/server.go", Role: "HTTP catalog, settings, revise, delete, and routing.", Reads: []string{"archive", "config", "templates"}, Writes: []string{"HTML pages", "next-prompt.txt"}, Algorithm: "Route by path, then render or call the matching handler."},
		{Path: "internal/server/search.go", Role: "Catalog embedding search and index cache.", Reads: []string{"catalog groups", "embeddings.json", "embedder"}, Writes: []string{"embeddings.json", "search JSON"}, Algorithm: "Collect docs → reuse cached vectors → embed only missing docs and new queries → cosine + keyword rank."},
		{Path: "internal/server/map.go", Role: "Serves the teaching page and answers map questions.", Reads: []string{"sysmap", "embedder", "explain model"}, Writes: []string{"/w/<id>/map HTML", "ask JSON"}, Algorithm: "Build map → retrieve nodes → explain from those nodes."},
		{Path: "internal/renderer/search.go", Role: "Search documents, hashes, cosine rank, and embeddings.json.", Reads: []string{"article HTML", "manifest"}, Writes: []string{"embeddings.json"}, Algorithm: "Title + summary + files + clipped body become one search document."},
		{Path: "internal/renderer/writer.go", Role: "Archive articles, status, next prompt, and revise sessions.", Reads: []string{".agent/spinloop"}, Writes: []string{"HTML", "manifest.json", "status.json"}, Algorithm: "Atomic write, short article ids, keep done status."},
		{Path: "internal/renderer/render.go", Role: "Turns templates into catalog, article, and revise pages.", Reads: []string{"templates", "ui CSS"}, Writes: []string{"HTML"}, Algorithm: "Execute embedded templates and inject status polling."},
		{Path: "internal/llm/client.go", Role: "OpenAI-compatible chat for explain and revise.", Reads: []string{"config"}, Writes: []string{"model replies"}, Algorithm: "Retry without temperature or JSON schema when the provider rejects them."},
		{Path: "internal/llm/embed.go", Role: "Calls /embeddings with the embed model.", Reads: []string{"config"}, Writes: []string{"vectors"}, Algorithm: "Batch input strings, keep response order by index."},
		{Path: "internal/config/config.go", Role: "Loads defaults, .env files, and process env.", Reads: []string{"~/.config/spinloop/.env"}, Writes: []string{"saved settings"}, Algorithm: "Later sources win only when process env does not already set the key."},
		{Path: "internal/sysmap/map.go", Role: "Indexes workspace source into file and function excerpts.", Reads: []string{"workspace source"}, Writes: []string{"code map"}, Algorithm: "Walk readable files, skip secrets, keep real excerpts for Ask."},
	}
}

func FunctionSummary(file, name string) string {
	if text, ok := functionBlurbs[file+" "+name]; ok {
		return text
	}
	if text, ok := functionBlurbs[name]; ok {
		return text
	}
	return ""
}

var functionBlurbs = map[string]string{
	"internal/server/search.go handleSearch":          "Reads q from /search, runs searchNotes, and returns ranked hits as JSON.",
	"internal/server/search.go searchNotes":           "Collects catalog docs, asks embedSearch for vectors, then ranks hits.",
	"internal/server/search.go embedSearch":           "Reuses cached note vectors and query vectors. Embeds only missing docs or a new query.",
	"internal/server/search.go persistEmbedIndexes":   "Writes embeddings.json only when a workspace index changed or stale ids were pruned.",
	"internal/server/search.go IndexArticle":          "Embeds a newly written note in the background so later searches can skip that document.",
	"internal/server/search.go searchTimeout":         "Caps catalog search at 20 seconds, or the configured timeout if that is shorter.",
	"internal/server/search.go loadCachedEmbedIndex":  "Loads embeddings.json once, then reuses the in-memory copy while the file mtime stays the same.",
	"internal/server/search.go storeCachedEmbedIndex": "Saves a fresh in-memory copy of one workspace embedding index.",
	"internal/server/search.go cachedQueryVec":        "Returns a previously embedded query vector so the same Search click does not spend tokens again.",
	"internal/server/search.go storeQueryVec":         "Remembers a query vector for this process.",
	"internal/server/search.go cloneEmbedIndex":       "Copies an index so cache readers cannot mutate the stored vectors.",
	"internal/server/search.go pruneEmbedIndex":       "Drops vectors for articles that no longer exist.",
	"internal/server/search.go articleSearchKey":      "Uses the short article id, or the filename if the id is missing.",
	"internal/server/search.go writeSearchJSON":       "Writes the search response as JSON.",
	"internal/server/search.go SetEmbedder":           "Attaches the embedding client used by catalog search and the map page.",
	"internal/renderer/search.go SearchDocument":      "Builds one text document from title, summary, workspace, files, and clipped article body.",
	"internal/renderer/search.go DocumentHash":        "Hashes model + document text so a changed note is re-embedded.",
	"internal/renderer/search.go CollectSearchDocs":   "Turns every catalog article into a search document.",
	"internal/renderer/search.go RankSearchHits":      "Scores cosine similarity, boosts keyword hits, then keeps the top matches.",
	"internal/renderer/search.go Cosine":              "Measures how close two embedding vectors are.",
	"internal/renderer/search.go KeywordScore":        "Gives an exact title, file, or text match a strong score.",
	"internal/llm/embed.go Embed":                     "Posts input strings to /embeddings and returns one vector per input.",
	"internal/llm/embed.go QueryEmbedText":            "Wraps a search query in the Qwen retrieval instruction.",
	"cmd/spinloop/main.go generate":                   "Asks the explain model for a JSON waiting note and writes the article.",
	"cmd/spinloop/main.go notifyJobDone":              "Marks the job done immediately, then starts recap generation in the background.",
	"cmd/spinloop/main.go generateRecap":              "Writes a short recap from the latest article, file excerpts, and git diff.",
	"internal/server/map.go handleMap":                "Renders the teaching page.",
	"internal/server/map.go handleMapAsk":             "Retrieves map nodes for a question and asks the explain model to teach from them.",
}
