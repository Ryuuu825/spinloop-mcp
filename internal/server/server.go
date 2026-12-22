package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/prompts"
	"spinloop-mcp/internal/renderer"
	"spinloop-mcp/internal/sysmap"
	"spinloop-mcp/internal/ui"
)

const portFallbackLimit = 32

type settingsStore interface {
	Get() config.Values
	Path() string
	Save(config.Values) error
}

type promptReviser interface {
	CompleteText(ctx context.Context, system, user string) (string, error)
}

type Server struct {
	mu           sync.RWMutex
	root         string
	url          string
	cfg          settingsStore
	archive      *renderer.Archive
	reviser      promptReviser
	embedder     noteEmbedder
	tutor        systemTutor
	searchMu     sync.Mutex
	embedIndexes map[string]cachedEmbedIndex
	queryVecs    map[string][]float32
	mapVecs      map[string][]float32
	codeMap      sysmap.Map
}

type settingsPage struct {
	CSS          template.CSS
	Path         string
	Saved        bool
	Error        string
	BaseURL      string
	APIKey       string
	Model        string
	ExplainModel string
	ReviseModel  string
	EmbedModel   string
	Timeout      int
	Port         int
	CFID         string
	CFSecret     string
	LivePort     int
}

func New(cfg settingsStore) *Server {
	return &Server{cfg: cfg}
}

func (s *Server) SetRoot(dir string) {
	s.mu.Lock()
	s.root = dir
	s.mu.Unlock()
}

func (s *Server) SetArchive(archive *renderer.Archive) {
	s.mu.Lock()
	s.archive = archive
	s.mu.Unlock()
}

func (s *Server) SetReviser(reviser promptReviser) {
	s.mu.Lock()
	s.reviser = reviser
	s.mu.Unlock()
}

func (s *Server) URL() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.url
}

func (s *Server) Start(port int) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handle)

	ln, chosen, err := listenLocal(port)
	if err != nil {
		return err
	}
	if chosen != port {
		log.Printf("port %d busy, using %d", port, chosen)
	}

	s.mu.Lock()
	s.url = "http://" + ln.Addr().String()
	s.mu.Unlock()

	go func() {
		if err := http.Serve(ln, mux); err != nil {
			log.Printf("spinloop http server stopped: %v", err)
		}
	}()
	return nil
}

func listenLocal(port int) (net.Listener, int, error) {
	var last error
	for i := 0; i < portFallbackLimit; i++ {
		candidate := port + i
		if candidate > 65535 {
			break
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", candidate))
		if err == nil {
			return ln, candidate, nil
		}
		last = err
		if !addrInUse(err) {
			return nil, 0, err
		}
	}
	if last == nil {
		last = fmt.Errorf("no free catalog port near %d", port)
	}
	return nil, 0, last
}

func addrInUse(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "address already in use")
}

func localJS(path string) []byte {
	switch path {
	case "/mermaid.min.js":
		return ui.MermaidJS()
	case "/marked.min.js":
		return ui.MarkedJS()
	case "/purify.min.js":
		return ui.PurifyJS()
	default:
		return nil
	}
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if body := localJS(r.URL.Path); body != nil {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(body)
		return
	}
	if r.URL.Path == "/settings" {
		s.handleSettings(w, r)
		return
	}
	if r.URL.Path == "/revise" {
		s.handleStandaloneRevise(w, r)
		return
	}
	if r.URL.Path == "/map" {
		s.handleMap(w, r)
		return
	}
	if r.URL.Path == "/map.json" {
		s.handleMapJSON(w, r)
		return
	}
	if r.URL.Path == "/map/ask" {
		s.handleMapAsk(w, r)
		return
	}
	if r.URL.Path == "/delete" {
		s.handleDelete(w, r)
		return
	}
	if r.URL.Path == "/next-prompt" {
		s.handleNextPrompt(w, r, s.rootDir())
		return
	}
	if r.URL.Path == "/next-prompt/revise" {
		s.handleRevisePrompt(w, r, s.rootDir())
		return
	}
	if strings.HasPrefix(r.URL.Path, "/w/") {
		rest := strings.TrimPrefix(r.URL.Path, "/w/")
		if id, name, ok := strings.Cut(rest, "/"); ok {
			if name == "map" || name == "map.json" {
				if _, found := s.workspaceDir(id); !found {
					http.NotFound(w, r)
					return
				}
				if name == "map.json" {
					s.handleMapJSON(w, r)
					return
				}
				s.handleMap(w, r)
				return
			}
			if name == "next-prompt" || name == "next-prompt/revise" {
				dir, found := s.workspaceDir(id)
				if !found {
					http.NotFound(w, r)
					return
				}
				if name == "next-prompt/revise" {
					s.handleRevisePrompt(w, r, dir)
					return
				}
				s.handleNextPrompt(w, r, dir)
				return
			}
		}
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	groups := s.catalogGroups()
	if r.URL.Path == "/" || r.URL.Path == "/index.html" {
		if len(groups) == 0 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(waitingPage()))
			return
		}
		page, err := renderer.RenderGroupedCatalog(groups)
		if err != nil {
			http.Error(w, "catalog unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
		return
	}
	if r.URL.Path == "/manifest.json" {
		s.writeManifest(w, groups)
		return
	}
	if r.URL.Path == "/search" {
		s.handleSearch(w, r)
		return
	}

	if strings.HasPrefix(r.URL.Path, "/w/") {
		s.serveWorkspaceFile(w, r, strings.TrimPrefix(r.URL.Path, "/w/"))
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	if !safeName(name) {
		http.NotFound(w, r)
		return
	}
	if dir, ok := s.findArticleDir(groups, name); ok {
		workspaceID := ""
		for _, group := range groups {
			if _, found := renderer.FindArticle(group.Articles, name); found {
				workspaceID = group.ID
				break
			}
		}
		s.serveResolvedArticle(w, r, dir, workspaceID, name)
		return
	}

	s.mu.RLock()
	root := s.root
	s.mu.RUnlock()
	if root == "" {
		http.NotFound(w, r)
		return
	}
	s.serveResolvedArticle(w, r, root, "", name)
}

func (s *Server) catalogGroups() []renderer.WorkspaceGroup {
	list, err := config.ListWorkspaces()
	if err != nil {
		list = nil
	}
	groups := make([]renderer.WorkspaceGroup, 0, len(list))
	for _, item := range list {
		dir := renderer.Dir(item.Path)
		s.ensureArticleIDs(dir)
		articles, status, err := renderer.ReadCatalog(dir)
		if err != nil {
			continue
		}
		groups = append(groups, renderer.WorkspaceGroup{
			ID:       item.ID,
			Name:     item.Name,
			Path:     item.Path,
			Articles: articles,
			Status:   status,
		})
	}
	if len(groups) == 0 {
		s.mu.RLock()
		root := s.root
		s.mu.RUnlock()
		if root != "" {
			s.ensureArticleIDs(root)
			articles, status, err := renderer.ReadCatalog(root)
			if err == nil {
				groups = append(groups, renderer.WorkspaceGroup{
					ID:       "local",
					Name:     filepath.Base(filepath.Dir(filepath.Dir(root))),
					Path:     filepath.Dir(filepath.Dir(root)),
					Articles: articles,
					Status:   status,
				})
			}
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return latestCreated(groups[i].Articles) > latestCreated(groups[j].Articles)
	})
	return groups
}

func latestCreated(articles []renderer.Article) string {
	latest := ""
	for _, article := range articles {
		if article.CreatedAt > latest {
			latest = article.CreatedAt
		}
	}
	return latest
}

func (s *Server) writeManifest(w http.ResponseWriter, groups []renderer.WorkspaceGroup) {
	type workspaceJSON struct {
		ID       string             `json:"id"`
		Name     string             `json:"name"`
		Path     string             `json:"path"`
		Status   renderer.Status    `json:"status"`
		Articles []renderer.Article `json:"articles"`
	}
	out := struct {
		Workspaces []workspaceJSON `json:"workspaces"`
	}{Workspaces: []workspaceJSON{}}
	for _, group := range groups {
		articles := group.Articles
		if articles == nil {
			articles = []renderer.Article{}
		}
		out.Workspaces = append(out.Workspaces, workspaceJSON{
			ID:       group.ID,
			Name:     group.Name,
			Path:     group.Path,
			Status:   group.Status,
			Articles: articles,
		})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) serveWorkspaceFile(w http.ResponseWriter, r *http.Request, rest string) {
	id, name, ok := strings.Cut(rest, "/")
	if !ok || id == "" || !safeName(name) {
		http.NotFound(w, r)
		return
	}
	item, found := config.FindWorkspace(id)
	if !found {
		s.mu.RLock()
		root := s.root
		s.mu.RUnlock()
		if id == "local" && root != "" {
			s.serveResolvedArticle(w, r, root, "local", name)
			return
		}
		http.NotFound(w, r)
		return
	}
	s.serveResolvedArticle(w, r, renderer.Dir(item.Path), id, name)
}

func (s *Server) findArticleDir(groups []renderer.WorkspaceGroup, name string) (string, bool) {
	for _, group := range groups {
		if _, ok := renderer.FindArticle(group.Articles, name); ok {
			if group.ID == "local" {
				s.mu.RLock()
				root := s.root
				s.mu.RUnlock()
				return root, root != ""
			}
			item, ok := config.FindWorkspace(group.ID)
			if ok {
				return renderer.Dir(item.Path), true
			}
		}
	}
	return "", false
}

func (s *Server) ensureArticleIDs(dir string) {
	s.mu.RLock()
	archive := s.archive
	s.mu.RUnlock()
	if archive == nil || dir == "" {
		return
	}
	_ = archive.EnsureArticleIDs(dir)
}

func (s *Server) serveResolvedArticle(w http.ResponseWriter, r *http.Request, dir, workspaceID, name string) {
	if name == "manifest.json" || name == "status.json" {
		s.serveCatalogFile(w, r, dir, name)
		return
	}
	s.ensureArticleIDs(dir)
	articles, _, err := renderer.ReadCatalog(dir)
	if err == nil {
		if article, ok := renderer.FindArticle(articles, name); ok {
			if article.ID != "" && name != article.ID && name != article.ID+".html" {
				target := "/" + article.ID
				if workspaceID != "" {
					target = "/w/" + workspaceID + "/" + article.ID
				}
				http.Redirect(w, r, target, http.StatusFound)
				return
			}
			s.serveCatalogFile(w, r, dir, article.Filename)
			return
		}
	}
	s.serveCatalogFile(w, r, dir, rendererArticleFile(name))
}

func rendererArticleFile(name string) string {
	if renderer.ValidArticleID(name) {
		return name + ".html"
	}
	return name
}

func (s *Server) serveCatalogFile(w http.ResponseWriter, r *http.Request, dir, name string) {
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(name, ".html") {
		raw, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := renderer.RefreshEmbeddedCSS(raw, string(ui.CSS()))
		if name != "index.html" {
			page = renderer.PrepareArticle(page)
		}
		_, _ = w.Write(page)
		return
	}
	http.ServeFile(w, r, path)
}

func (s *Server) rootDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

func (s *Server) workspaceDir(id string) (string, bool) {
	if item, found := config.FindWorkspace(id); found {
		return renderer.Dir(item.Path), true
	}
	if id == "local" {
		if root := s.rootDir(); root != "" {
			return root, true
		}
	}
	return "", false
}

func (s *Server) handleNextPrompt(w http.ResponseWriter, r *http.Request, dir string) {
	if dir == "" {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		articleID := strings.TrimSpace(r.URL.Query().Get("article_id"))
		session, err := renderer.ReadPromptSession(dir, articleID)
		if err != nil {
			http.Error(w, "could not read prompt", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"prompt": session.Prompt, "chat": session.Chat, "article_id": articleID})
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 40<<10)
		var payload struct {
			Prompt    string `json:"prompt"`
			ArticleID string `json:"article_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "could not read prompt", http.StatusBadRequest)
			return
		}
		if len(payload.Prompt) > 32<<10 {
			http.Error(w, "prompt is too long", http.StatusBadRequest)
			return
		}
		session := renderer.PromptSession{Prompt: payload.Prompt, Chat: []renderer.PromptTurn{}}
		if renderer.ValidArticleID(payload.ArticleID) {
			saved, err := renderer.WritePromptSession(dir, payload.ArticleID, payload.Prompt)
			if err != nil {
				http.Error(w, "could not save prompt", http.StatusInternalServerError)
				return
			}
			session = saved
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"prompt": session.Prompt, "chat": session.Chat, "article_id": payload.ArticleID})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleRevisePrompt(w http.ResponseWriter, r *http.Request, dir string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if dir == "" {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	s.mu.RLock()
	reviser := s.reviser
	timeout := 120 * time.Second
	if s.cfg != nil {
		timeout = s.cfg.Get().Timeout
	}
	s.mu.RUnlock()
	if reviser == nil {
		http.Error(w, "secondary model unavailable", http.StatusServiceUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 40<<10)
	var payload struct {
		Prompt    string `json:"prompt"`
		Title     string `json:"title"`
		Article   string `json:"article"`
		ArticleID string `json:"article_id"`
		Bad       bool   `json:"bad"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "could not read prompt", http.StatusBadRequest)
		return
	}
	title, article := "", ""
	user := prompts.ReviseStandaloneUser(payload.Prompt)
	retryUser := prompts.ReviseStandaloneRetryUser(payload.Prompt)
	if !payload.Bad {
		title, article = fillArticleContext(dir, payload.ArticleID, payload.Title, payload.Article)
		user = prompts.ReviseUser(payload.Prompt, title, article)
		retryUser = prompts.ReviseRetryUser(payload.Prompt, title, article)
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	revised, err := reviseWithModel(ctx, reviser, payload.Prompt, user, retryUser)
	if err != nil {
		log.Printf("prompt revise failed: %v", err)
		http.Error(w, "could not revise prompt", http.StatusBadGateway)
		return
	}
	chat := []renderer.PromptTurn{{Original: payload.Prompt, Revised: revised}}
	if renderer.ValidArticleID(payload.ArticleID) {
		session, err := renderer.AppendPromptSession(dir, payload.ArticleID, revised, renderer.PromptTurn{Original: payload.Prompt, Revised: revised})
		if err != nil {
			http.Error(w, "could not save revise chat", http.StatusInternalServerError)
			return
		}
		chat = session.Chat
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"original":   payload.Prompt,
		"revised":    revised,
		"prompt":     revised,
		"chat":       chat,
		"title":      title,
		"article_id": payload.ArticleID,
	})
}

func (s *Server) handleStandaloneRevise(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		html, err := renderer.RenderRevisePage()
		if err != nil {
			http.Error(w, "revise page unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(html)
	case http.MethodPost:
		s.mu.RLock()
		reviser := s.reviser
		timeout := 120 * time.Second
		if s.cfg != nil {
			timeout = s.cfg.Get().Timeout
		}
		s.mu.RUnlock()
		if reviser == nil {
			http.Error(w, "secondary model unavailable", http.StatusServiceUnavailable)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 40<<10)
		var payload struct {
			Prompt string `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "could not read prompt", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		revised, err := reviseWithModel(ctx, reviser, payload.Prompt, prompts.ReviseStandaloneUser(payload.Prompt), prompts.ReviseStandaloneRetryUser(payload.Prompt))
		if err != nil {
			log.Printf("standalone revise failed: %v", err)
			http.Error(w, "could not revise prompt", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"original": payload.Prompt,
			"revised":  revised,
			"prompt":   revised,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func fillArticleContext(dir, articleID, title, article string) (string, string) {
	title = strings.TrimSpace(title)
	article = strings.TrimSpace(article)
	if title != "" && article != "" {
		return title, article
	}
	if strings.TrimSpace(articleID) == "" {
		return title, article
	}
	gotTitle, gotArticle, err := renderer.ArticleContext(dir, articleID)
	if err != nil {
		return title, article
	}
	if title == "" {
		title = gotTitle
	}
	if article == "" {
		article = gotArticle
	}
	return title, article
}

func reviseWithModel(ctx context.Context, reviser promptReviser, draft, user, retryUser string) (string, error) {
	revised, err := reviser.CompleteText(ctx, prompts.ReviseSystem(), user)
	if err != nil {
		return "", err
	}
	revised = cleanRevisedPrompt(revised)
	if !staysWithDraft(draft, revised) {
		retry, retryErr := reviser.CompleteText(ctx, prompts.ReviseSystem(), retryUser)
		if retryErr != nil {
			log.Printf("prompt revise retry failed: %v", retryErr)
			revised = strings.TrimSpace(draft)
		} else {
			revised = cleanRevisedPrompt(retry)
			if !staysWithDraft(draft, revised) {
				revised = strings.TrimSpace(draft)
			}
		}
	}
	if revised == "" {
		return "", fmt.Errorf("secondary model returned an empty prompt")
	}
	return revised, nil
}

func staysWithDraft(draft, revised string) bool {
	draft = strings.TrimSpace(draft)
	revised = strings.TrimSpace(revised)
	if draft == "" || revised == "" {
		return false
	}
	if strings.EqualFold(draft, revised) {
		return true
	}
	words := draftWords(draft)
	if len(words) == 0 {
		return len([]rune(revised)) <= max(len([]rune(draft))*4, 24)
	}
	lower := strings.ToLower(revised)
	hits := 0
	for _, word := range words {
		if strings.Contains(lower, word) {
			hits++
		}
	}
	if hits == 0 {
		return false
	}
	draftRunes := len([]rune(draft))
	revisedRunes := len([]rune(revised))
	if draftRunes < 80 && revisedRunes > draftRunes*8 && revisedRunes > 280 {
		return false
	}
	return true
}

func draftWords(draft string) []string {
	fields := strings.Fields(strings.ToLower(draft))
	words := make([]string, 0, len(fields))
	for _, word := range fields {
		word = strings.Trim(word, `"'.,!?;:()[]{}`)
		if len([]rune(word)) < 2 {
			continue
		}
		words = append(words, word)
	}
	return words
}

func cleanRevisedPrompt(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```")
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
		if i := strings.LastIndex(text, "```"); i >= 0 {
			text = text[:i]
		}
	}
	return strings.TrimSpace(text)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "could not read form", http.StatusBadRequest)
		return
	}

	s.mu.RLock()
	root := s.root
	archive := s.archive
	s.mu.RUnlock()

	if archive == nil {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	filename := strings.TrimSpace(r.FormValue("filename"))
	dir := root
	if id := strings.TrimSpace(r.FormValue("workspace")); id != "" {
		if item, ok := config.FindWorkspace(id); ok {
			dir = renderer.Dir(item.Path)
		} else if id != "local" || root == "" {
			http.Error(w, "unknown workspace", http.StatusBadRequest)
			return
		}
	}
	if dir == "" {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := archive.DeleteFromDir(dir, filename); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if s.cfg == nil {
		http.Error(w, "settings unavailable", http.StatusServiceUnavailable)
		return
	}

	page := s.settingsFromStore()
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.writeSettings(w, page)
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			page.Error = "Could not read the form."
			s.writeSettings(w, page)
			return
		}
		next := s.cfg.Get()
		next.BaseURL = r.FormValue("base_url")
		if key := strings.TrimSpace(r.FormValue("api_key")); key != "" {
			next.APIKey = key
		}
		next.ExplainModel = r.FormValue("explain_model")
		if strings.TrimSpace(next.ExplainModel) == "" {
			next.ExplainModel = r.FormValue("model")
		}
		next.ReviseModel = r.FormValue("revise_model")
		next.EmbedModel = r.FormValue("embed_model")
		next.Model = next.ExplainModel
		if n, err := strconv.Atoi(strings.TrimSpace(r.FormValue("timeout"))); err == nil && n > 0 {
			next.Timeout = time.Duration(n) * time.Second
		}
		if n, err := strconv.Atoi(strings.TrimSpace(r.FormValue("port"))); err == nil && n > 0 {
			next.Port = n
		}
		next.CFID = r.FormValue("cf_id")
		if secret := strings.TrimSpace(r.FormValue("cf_secret")); secret != "" {
			next.CFSecret = secret
		}
		if err := s.cfg.Save(next); err != nil {
			page.Error = err.Error()
			s.writeSettings(w, page)
			return
		}
		page = s.settingsFromStore()
		page.Saved = true
		s.writeSettings(w, page)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) settingsFromStore() settingsPage {
	vals := s.cfg.Get()
	livePort := vals.Port
	if url := s.URL(); url != "" {
		if _, port, err := net.SplitHostPort(strings.TrimPrefix(url, "http://")); err == nil {
			if n, err := strconv.Atoi(port); err == nil {
				livePort = n
			}
		}
	}
	return settingsPage{
		CSS:          ui.CSS(),
		Path:         s.cfg.Path(),
		BaseURL:      vals.BaseURL,
		APIKey:       config.MaskSecret(vals.APIKey),
		Model:        vals.ExplainModel,
		ExplainModel: vals.ExplainModel,
		ReviseModel:  vals.ReviseModel,
		EmbedModel:   vals.EmbedModel,
		Timeout:      vals.TimeoutSeconds(),
		Port:         vals.Port,
		CFID:         vals.CFID,
		CFSecret:     config.MaskSecret(vals.CFSecret),
		LivePort:     livePort,
	}
}

func (s *Server) writeSettings(w http.ResponseWriter, page settingsPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := settingsTmpl.Execute(w, page); err != nil {
		log.Printf("settings render failed: %v", err)
	}
}

func safeName(name string) bool {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	return strings.HasSuffix(name, ".html") || renderer.ValidArticleID(name) || name == "manifest.json" || name == "status.json"
}

func waitingPage() string {
	return `<!DOCTYPE html>
<html lang="en" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Spinloop</title>
  <style>` + string(ui.CSS()) + `</style>
</head>
<body>
  <nav class="container-fluid">
    <ul><li><strong class="brand">Spinloop</strong></li></ul>
    <ul>
      <li><a href="/revise">Revise</a></li>
      <li><a href="/settings">Settings</a></li>
    </ul>
  </nav>
  <main class="container">
    <article class="waiting-card">
      <h1>Spinloop is waiting</h1>
      <p>The first explanation page will land here.</p>
      <p><a href="/settings">Open settings</a></p>
    </article>
  </main>
  <script>
    async function watchCatalog() {
      try {
        const res = await fetch("/manifest.json", { cache: "no-store" });
        if (!res.ok) return;
        const data = JSON.parse(await res.text());
        if (Array.isArray(data) ? data.length : (data.workspaces || []).length) location.replace("/");
      } catch (_) {}
    }
    setInterval(watchCatalog, 2000);
    watchCatalog();
  </script>
</body>
</html>`
}

var settingsTmpl = template.Must(template.New("settings").Parse(`<!DOCTYPE html>
<html lang="en" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Settings · Spinloop</title>
  <style>{{.CSS}}</style>
</head>
<body>
  <nav class="container-fluid">
    <ul><li><a href="/"><strong class="brand">Spinloop</strong></a></li></ul>
    <ul>
      <li><a href="/">Catalog</a></li>
      <li><a href="/revise">Revise</a></li>
    </ul>
  </nav>
  <main class="container settings-page">
    <header class="hero">
      <h1>Settings</h1>
      <p>Model and access values.</p>
    </header>
    {{if .Saved}}
    <article class="status-banner done">
      <strong>Saved</strong>
      <p>New renders use these values now.</p>
    </article>
    {{end}}
    {{if .Error}}
    <article class="status-banner error">
      <strong>Could not save</strong>
      <p>{{.Error}}</p>
    </article>
    {{end}}
    <form method="post" action="/settings" class="settings-form">
      <article class="settings-card">
        <header class="settings-head">
          <h2>Model</h2>
        </header>
        <div class="settings-grid">
          <label>Base URL
            <input name="base_url" value="{{.BaseURL}}" required autocomplete="off">
          </label>
          <label>Explain model
            <input name="explain_model" value="{{.ExplainModel}}" required autocomplete="off">
            <small>Writes the article.</small>
          </label>
        </div>
        <div class="settings-grid">
          <label>Revise model
            <input name="revise_model" value="{{.ReviseModel}}" required autocomplete="off">
            <small>Rewrites the draft.</small>
          </label>
          <label>Embed model
            <input name="embed_model" value="{{.EmbedModel}}" required autocomplete="off">
            <small>Catalog search.</small>
          </label>
        </div>
        <div class="settings-grid">
          <label>API key
            <input name="api_key" type="password" placeholder="{{if .APIKey}}Leave blank to keep the saved key{{else}}Optional{{end}}" autocomplete="off">
          </label>
        </div>
        <div class="settings-grid">
          <label>Timeout
            <input name="timeout" type="number" min="1" value="{{.Timeout}}" required>
            <small>Seconds</small>
          </label>
          <label>Port
            <input name="port" type="number" min="1" value="{{.Port}}" required>
            <small>Live on {{.LivePort}}. Restart to apply.</small>
          </label>
        </div>
      </article>
      <article class="settings-card">
        <header class="settings-head">
          <h2>Cloudflare Access</h2>
        </header>
        <div class="settings-grid">
          <label>Client ID
            <input name="cf_id" value="{{.CFID}}" autocomplete="off">
          </label>
          <label>Client secret
            <input name="cf_secret" type="password" placeholder="{{if .CFSecret}}Leave blank to keep saved{{else}}Optional{{end}}" autocomplete="off">
          </label>
        </div>
      </article>
      <div class="settings-actions">
        <p>Blank secrets stay unchanged. MCP env still wins on next launch.</p>
        <button type="submit">Save settings</button>
      </div>
    </form>
  </main>
</body>
</html>`))
