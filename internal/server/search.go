package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"spinloop-mcp/internal/llm"
	"spinloop-mcp/internal/renderer"
)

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

	indexes := map[string]renderer.EmbedIndex{}
	for i, doc := range docs {
		dir := renderer.Dir(doc.WorkspacePath)
		index, ok := indexes[dir]
		if !ok {
			index = renderer.LoadEmbedIndex(dir)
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

	inputs := append([]string{llm.QueryEmbedText(query)}, pending...)
	embedded, err := embedder.Embed(ctx, inputs)
	if err != nil {
		return nil, vectors, err
	}
	queryVec := embedded[0]
	for i, docIndex := range missing {
		doc := docs[docIndex]
		vec := embedded[i+1]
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
	}
	for dir, index := range indexes {
		if err := renderer.SaveEmbedIndex(dir, pruneEmbedIndex(index, docs, dir)); err != nil {
			log.Printf("embed index write failed: %v", err)
		}
	}
	return queryVec, vectors, nil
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
	text := renderer.SearchDocument(filepath.Base(workspace), article, body)
	model := embedder.EmbedModel()
	vectors, err := embedder.Embed(ctx, []string{text})
	if err != nil {
		log.Printf("article embed failed: %v", err)
		return
	}
	index := renderer.LoadEmbedIndex(dir)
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
	}
}

func (s *Server) searchTimeout() time.Duration {
	if s.cfg == nil {
		return 30 * time.Second
	}
	timeout := s.cfg.Get().Timeout
	if timeout <= 0 {
		return 30 * time.Second
	}
	return timeout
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
