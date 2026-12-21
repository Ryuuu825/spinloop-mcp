package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/llm"
	"spinloop-mcp/internal/renderer"
)

const searchTimeout = 20 * time.Second

type cachedEmbedIndex struct {
	mod   time.Time
	index renderer.EmbedIndex
}

type noteEmbedder interface {
	Embed(ctx context.Context, inputs []string) ([][]float32, error)
	EmbedModel() string
}

func (s *Server) SetEmbedder(embedder noteEmbedder) {
	s.mu.Lock()
	s.embedder = embedder
	s.mu.Unlock()
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	out := struct {
		Query string               `json:"query"`
		Hits  []renderer.SearchHit `json:"hits"`
		Error string               `json:"error,omitempty"`
	}{Query: query, Hits: []renderer.SearchHit{}}
	if query == "" {
		writeSearchJSON(w, out)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.searchTimeout())
	defer cancel()
	hits, err := s.searchNotes(ctx, query)
	if err != nil {
		log.Printf("catalog search failed: %v", err)
		out.Error = "Could not search notes."
		if len(hits) > 0 {
			out.Hits = hits
			out.Error = ""
		}
	} else {
		out.Hits = hits
	}
	writeSearchJSON(w, out)
}

func (s *Server) searchNotes(ctx context.Context, query string) ([]renderer.SearchHit, error) {
	groups := s.catalogGroups()
	docs := renderer.CollectSearchDocs(groups)
	vectors := map[string][]float32{}
	var queryVec []float32
	var embedErr error

	s.mu.RLock()
	embedder := s.embedder
	s.mu.RUnlock()
	if embedder != nil && len(docs) > 0 {
		queryVec, vectors, embedErr = s.embedSearch(ctx, embedder, docs, query)
	}

	hits := renderer.RankSearchHits(query, docs, queryVec, vectors)
	if hits == nil {
		hits = []renderer.SearchHit{}
	}
	return hits, embedErr
}

func (s *Server) embedSearch(ctx context.Context, embedder noteEmbedder, docs []renderer.SearchDoc, query string) ([]float32, map[string][]float32, error) {
	model := embedder.EmbedModel()
	vectors := map[string][]float32{}
	missing := make([]int, 0)
	pending := make([]string, 0)
	dirty := map[string]bool{}

	indexes := map[string]renderer.EmbedIndex{}
	for i, doc := range docs {
		dir := renderer.Dir(doc.WorkspacePath)
		index, ok := indexes[dir]
		if !ok {
			index = s.loadCachedEmbedIndex(dir)
			indexes[dir] = index
		}
		hash := renderer.DocumentHash(model, doc.Text)
		docs[i].Hash = hash
		key := doc.WorkspaceID + "/" + articleSearchKey(doc.Article)
		item, found := index.Items[articleSearchKey(doc.Article)]
		if found && index.Model == model && item.Hash == hash && len(item.Vector) > 0 {
			vectors[key] = item.Vector
			continue
		}
		missing = append(missing, i)
		pending = append(pending, doc.Text)
	}

	queryKey := model + "\n" + strings.TrimSpace(query)
	queryVec := s.cachedQueryVec(queryKey)
	if len(queryVec) > 0 && len(pending) == 0 {
		s.persistEmbedIndexes(indexes, docs, dirty)
		return queryVec, vectors, nil
	}

	inputs := pending
	if len(queryVec) == 0 {
		inputs = append([]string{llm.QueryEmbedText(query)}, pending...)
	}
	embedded, err := embedder.Embed(ctx, inputs)
	if err != nil {
		return queryVec, vectors, err
	}
	offset := 0
	if len(queryVec) == 0 {
		queryVec = embedded[0]
		s.storeQueryVec(queryKey, queryVec)
		offset = 1
	}
	for i, docIndex := range missing {
		doc := docs[docIndex]
		vec := embedded[i+offset]
		key := doc.WorkspaceID + "/" + articleSearchKey(doc.Article)
		vectors[key] = vec
		dir := renderer.Dir(doc.WorkspacePath)
		index := indexes[dir]
		index.Model = model
		if index.Items == nil {
			index.Items = map[string]renderer.EmbedItem{}
		}
		index.Items[articleSearchKey(doc.Article)] = renderer.EmbedItem{Hash: doc.Hash, Vector: vec}
		indexes[dir] = index
		dirty[dir] = true
	}
	s.persistEmbedIndexes(indexes, docs, dirty)
	return queryVec, vectors, nil
}

func (s *Server) persistEmbedIndexes(indexes map[string]renderer.EmbedIndex, docs []renderer.SearchDoc, dirty map[string]bool) {
	for dir, index := range indexes {
		before := len(index.Items)
		pruned := pruneEmbedIndex(index, docs, dir)
		if !dirty[dir] && len(pruned.Items) == before {
			continue
		}
		if err := renderer.SaveEmbedIndex(dir, pruned); err != nil {
			log.Printf("embed index write failed: %v", err)
			continue
		}
		s.storeCachedEmbedIndex(dir, pruned)
	}
}

func (s *Server) IndexArticle(workspace string, article renderer.Article) {
	s.mu.RLock()
	embedder := s.embedder
	timeout := s.searchTimeout()
	s.mu.RUnlock()
	if embedder == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	dir := renderer.Dir(workspace)
	_, body, err := renderer.ArticleContext(dir, article.ID)
	if err != nil {
		body = ""
	}
	workspaceName := filepath.Base(workspace)
	if item, ok := config.FindWorkspace(config.WorkspaceID(workspace)); ok && strings.TrimSpace(item.Name) != "" {
		workspaceName = item.Name
	}
	text := renderer.SearchDocument(workspaceName, article, body)
	model := embedder.EmbedModel()
	vectors, err := embedder.Embed(ctx, []string{text})
	if err != nil {
		log.Printf("article embed failed: %v", err)
		return
	}
	index := s.loadCachedEmbedIndex(dir)
	if index.Model != model {
		index = renderer.EmbedIndex{Model: model, Items: map[string]renderer.EmbedItem{}}
	}
	index.Model = model
	index.Items[articleSearchKey(article)] = renderer.EmbedItem{
		Hash:   renderer.DocumentHash(model, text),
		Vector: vectors[0],
	}
	if err := renderer.SaveEmbedIndex(dir, index); err != nil {
		log.Printf("embed index write failed: %v", err)
		return
	}
	s.storeCachedEmbedIndex(dir, index)
}

func (s *Server) searchTimeout() time.Duration {
	if s.cfg == nil {
		return searchTimeout
	}
	timeout := s.cfg.Get().Timeout
	if timeout <= 0 || timeout > searchTimeout {
		return searchTimeout
	}
	return timeout
}

func (s *Server) loadCachedEmbedIndex(dir string) renderer.EmbedIndex {
	path := filepath.Join(dir, "embeddings.json")
	mod := time.Time{}
	if info, err := os.Stat(path); err == nil {
		mod = info.ModTime()
	}
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if cached, ok := s.embedIndexes[dir]; ok && cached.mod.Equal(mod) && cached.index.Items != nil {
		return cloneEmbedIndex(cached.index)
	}
	index := renderer.LoadEmbedIndex(dir)
	if s.embedIndexes == nil {
		s.embedIndexes = map[string]cachedEmbedIndex{}
	}
	s.embedIndexes[dir] = cachedEmbedIndex{mod: mod, index: cloneEmbedIndex(index)}
	return index
}

func (s *Server) storeCachedEmbedIndex(dir string, index renderer.EmbedIndex) {
	mod := time.Time{}
	if info, err := os.Stat(filepath.Join(dir, "embeddings.json")); err == nil {
		mod = info.ModTime()
	}
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if s.embedIndexes == nil {
		s.embedIndexes = map[string]cachedEmbedIndex{}
	}
	s.embedIndexes[dir] = cachedEmbedIndex{mod: mod, index: cloneEmbedIndex(index)}
}

func (s *Server) cachedQueryVec(key string) []float32 {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	vec := s.queryVecs[key]
	if len(vec) == 0 {
		return nil
	}
	out := make([]float32, len(vec))
	copy(out, vec)
	return out
}

func (s *Server) storeQueryVec(key string, vec []float32) {
	if len(vec) == 0 {
		return
	}
	copied := make([]float32, len(vec))
	copy(copied, vec)
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if s.queryVecs == nil {
		s.queryVecs = map[string][]float32{}
	}
	s.queryVecs[key] = copied
}

func cloneEmbedIndex(index renderer.EmbedIndex) renderer.EmbedIndex {
	out := renderer.EmbedIndex{Model: index.Model, Items: map[string]renderer.EmbedItem{}}
	for id, item := range index.Items {
		vec := make([]float32, len(item.Vector))
		copy(vec, item.Vector)
		out.Items[id] = renderer.EmbedItem{Hash: item.Hash, Vector: vec}
	}
	return out
}

func pruneEmbedIndex(index renderer.EmbedIndex, docs []renderer.SearchDoc, dir string) renderer.EmbedIndex {
	keep := map[string]bool{}
	for _, doc := range docs {
		if renderer.Dir(doc.WorkspacePath) == dir {
			keep[articleSearchKey(doc.Article)] = true
		}
	}
	for id := range index.Items {
		if !keep[id] {
			delete(index.Items, id)
		}
	}
	return index
}

func articleSearchKey(article renderer.Article) string {
	if article.ID != "" {
		return article.ID
	}
	return article.Filename
}

func writeSearchJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(payload)
}
