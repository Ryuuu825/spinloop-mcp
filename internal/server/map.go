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
	"spinloop-mcp/internal/sysmap"
)

type mapFileView struct {
	Path     string
	Role     string
	Excerpt  string
	Markdown bool
}

type mapPageView struct {
	Root       string
	Name       string
	Brief      string
	Start      string
	System     sysmap.QA
	Changes    sysmap.QA
	Files      []mapFileView
	Mermaid    string
	Workspaces []sysmap.WorkspaceLink
}

type systemTutor interface {
	CompleteText(ctx context.Context, system, user string) (string, error)
}

func (s *Server) SetTutor(tutor systemTutor) {
	s.mu.Lock()
	s.tutor = tutor
	s.mu.Unlock()
}

func (s *Server) handleMap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	html, err := renderer.RenderMapPage(mapPageFrom(s.systemMap(r)))
	if err != nil {
		http.Error(w, "map page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(html)
}

func (s *Server) handleMapJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeSearchJSON(w, s.systemMap(r))
}

func (s *Server) handleMapAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var payload struct {
		Question  string `json:"question"`
		Workspace string `json:"workspace"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "could not read question", http.StatusBadRequest)
		return
	}
	question := strings.TrimSpace(payload.Question)
	if question == "" {
		http.Error(w, "question is empty", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.mapAskTimeout())
	defer cancel()
	hits, answer, err := s.askSystemMap(ctx, s.mapRoot(r, payload.Workspace), question)
	out := map[string]any{
		"question": question,
		"answer":   answer,
		"hits":     mapAskHits(hits),
	}
	if err != nil {
		log.Printf("map ask failed: %v", err)
		if answer == "" {
			http.Error(w, "could not explain the system", http.StatusBadGateway)
			return
		}
		out["error"] = "The explain model was unavailable, so this answer uses the map notes only."
	}
	writeSearchJSON(w, out)
}

func mapPageFrom(codeMap sysmap.Map) mapPageView {
	files := make([]mapFileView, 0, len(codeMap.Files))
	for _, file := range codeMap.Files {
		files = append(files, mapFileView{
			Path:     file.Path,
			Role:     file.Role,
			Excerpt:  file.Excerpt,
			Markdown: renderer.LooksLikeMarkdown(file.Path, file.Excerpt),
		})
	}
	return mapPageView{
		Root:       codeMap.Root,
		Name:       codeMap.Name,
		Brief:      codeMap.Brief,
		Start:      codeMap.Start,
		System:     codeMap.System,
		Changes:    codeMap.Changes,
		Files:      files,
		Mermaid:    codeMap.Mermaid,
		Workspaces: codeMap.Workspaces,
	}
}

func mapAskHits(hits []sysmap.Hit) []map[string]any {
	out := make([]map[string]any, 0, len(hits))
	for _, hit := range hits {
		out = append(out, map[string]any{
			"node":     hit.Node,
			"score":    hit.Score,
			"markdown": renderer.LooksLikeMarkdown(hit.Node.File, hit.Node.Excerpt),
		})
	}
	return out
}

func (s *Server) systemMap(r *http.Request) sysmap.Map {
	root := s.mapRoot(r, s.mapWorkspaceID(r))
	codeMap := sysmap.Build(root)
	codeMap.Workspaces = s.mapWorkspaces()
	return codeMap
}

func (s *Server) mapWorkspaceID(r *http.Request) string {
	if id := strings.TrimSpace(r.URL.Query().Get("workspace")); id != "" {
		return id
	}
	rest := strings.TrimPrefix(r.URL.Path, "/w/")
	if rest == r.URL.Path {
		return ""
	}
	id, name, ok := strings.Cut(rest, "/")
	if ok && (name == "map" || name == "map.json") {
		return id
	}
	return ""
}

func (s *Server) mapRoot(r *http.Request, workspaceID string) string {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID != "" {
		if dir, ok := s.workspaceDir(workspaceID); ok {
			return filepath.Dir(filepath.Dir(dir))
		}
	}
	if root := s.rootDir(); root != "" {
		return filepath.Dir(filepath.Dir(root))
	}
	return sysmap.FindRoot()
}

func (s *Server) mapWorkspaces() []sysmap.WorkspaceLink {
	groups := s.catalogGroups()
	out := make([]sysmap.WorkspaceLink, 0, len(groups))
	for _, group := range groups {
		if group.Path == "" {
			continue
		}
		out = append(out, sysmap.WorkspaceLink{ID: group.ID, Name: group.Name, Path: group.Path})
	}
	return out
}

func (s *Server) askSystemMap(ctx context.Context, root, question string) ([]sysmap.Hit, string, error) {
	codeMap := sysmap.Build(root)
	vectors := map[string][]float32{}
	var queryVec []float32

	s.mu.RLock()
	embedder := s.embedder
	tutor := s.tutor
	s.mu.RUnlock()

	if embedder != nil && len(codeMap.Nodes) > 0 {
		queryVec, vectors = s.embedMap(ctx, embedder, codeMap.Nodes, question)
	}
	hits := sysmap.RankAskHits(question, codeMap.Nodes, queryVec, vectors)
	if hits == nil {
		hits = []sysmap.Hit{}
	}
	fallback := sysmap.FallbackAnswer(hits)
	if tutor == nil {
		return hits, fallback, nil
	}
	answer, err := tutor.CompleteText(ctx, sysmap.AskSystem(), sysmap.AskUser(question, sysmap.AskContext(hits)))
	if err != nil {
		return hits, fallback, err
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return hits, fallback, nil
	}
	return hits, answer, nil
}

func (s *Server) embedMap(ctx context.Context, embedder noteEmbedder, nodes []sysmap.Node, question string) ([]float32, map[string][]float32) {
	model := embedder.EmbedModel()
	vectors := map[string][]float32{}
	pending := make([]sysmap.Node, 0)
	inputs := make([]string, 0)

	s.searchMu.Lock()
	if s.mapVecs == nil {
		s.mapVecs = map[string][]float32{}
	}
	for _, node := range nodes {
		key := mapVecKey(model, node)
		if vec := s.mapVecs[key]; len(vec) > 0 {
			vectors[node.ID] = vec
			continue
		}
		pending = append(pending, node)
		inputs = append(inputs, node.Text)
	}
	queryKey := model + "\nmap\n" + strings.TrimSpace(question)
	queryVec := s.queryVecs[queryKey]
	s.searchMu.Unlock()

	if len(queryVec) > 0 && len(pending) == 0 {
		return queryVec, vectors
	}
	embedInputs := inputs
	if len(queryVec) == 0 {
		embedInputs = append([]string{llm.MapQueryEmbedText(question)}, inputs...)
	}
	embedded, err := embedder.Embed(ctx, embedInputs)
	if err != nil {
		log.Printf("map embed failed: %v", err)
		return queryVec, vectors
	}
	offset := 0
	if len(queryVec) == 0 {
		queryVec = embedded[0]
		s.storeQueryVec(queryKey, queryVec)
		offset = 1
	}
	s.searchMu.Lock()
	if s.mapVecs == nil {
		s.mapVecs = map[string][]float32{}
	}
	for i, node := range pending {
		vec := embedded[i+offset]
		s.mapVecs[mapVecKey(model, node)] = vec
		vectors[node.ID] = vec
	}
	s.searchMu.Unlock()
	return queryVec, vectors
}

func mapVecKey(model string, node sysmap.Node) string {
	return model + "\n" + node.ID + "\n" + node.Text
}

func (s *Server) mapAskTimeout() time.Duration {
	if s.cfg == nil {
		return 60 * time.Second
	}
	timeout := s.cfg.Get().Timeout
	if timeout <= 0 {
		return 60 * time.Second
	}
	return timeout
}
