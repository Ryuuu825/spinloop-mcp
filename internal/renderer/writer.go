package renderer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Article struct {
	ID        string   `json:"id"`
	Filename  string   `json:"filename"`
	Legacy    string   `json:"legacy,omitempty"`
	Title     string   `json:"title"`
	Style     string   `json:"style"`
	Summary   string   `json:"summary"`
	CreatedAt string   `json:"created_at"`
	Files     []string `json:"files,omitempty"`
}

var (
	articleIDPattern  = regexp.MustCompile(`^[0-9a-f]{12}$`)
	legacyNamePattern = regexp.MustCompile(`^\d{8}-\d{6}-.+\.html$`)
)

type Recap struct {
	Changed  []string `json:"changed"`
	Files    []string `json:"files"`
	Leftover string   `json:"leftover,omitempty"`
}

type Status struct {
	State      string `json:"state"`
	Title      string `json:"title,omitempty"`
	Style      string `json:"style,omitempty"`
	Error      string `json:"error,omitempty"`
	Message    string `json:"message,omitempty"`
	RecapState string `json:"recap_state,omitempty"`
	RecapError string `json:"recap_error,omitempty"`
	Recap      *Recap `json:"recap,omitempty"`
}

type Archive struct {
	mu sync.Mutex
}

func Dir(workspace string) string {
	return filepath.Join(workspace, ".agent", "spinloop")
}

func (a *Archive) WriteToy(workspace, style, title, summary string, html []byte) (Article, error) {
	return a.WriteToyFiles(workspace, style, title, summary, html, nil)
}

func (a *Archive) WriteToyFiles(workspace, style, title, summary string, html []byte, files []string) (Article, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	dir := Dir(workspace)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Article{}, err
	}

	articles, err := loadManifest(dir)
	if err != nil {
		return Article{}, err
	}

	now := time.Now()
	id := newArticleID(dir, articles)
	filename := id + ".html"
	if err := atomicWrite(filepath.Join(dir, filename), html); err != nil {
		return Article{}, err
	}

	article := Article{
		ID:        id,
		Filename:  filename,
		Title:     title,
		Style:     style,
		Summary:   clipText(summary, 140),
		CreatedAt: now.Format(time.RFC3339),
		Files:     cleanArticleFiles(files),
	}
	articles = append([]Article{article}, articles...)
	if loadStatus(dir).State != "done" {
		if err := writeStatus(dir, Status{}); err != nil {
			return Article{}, err
		}
	}
	if err := writeCatalog(dir, articles); err != nil {
		return Article{}, err
	}
	return article, nil
}

func (a *Archive) SetStatus(workspace string, status Status) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	dir := Dir(workspace)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeStatus(dir, status); err != nil {
		return err
	}
	articles, err := loadManifest(dir)
	if err != nil {
		return err
	}
	return writeCatalog(dir, articles)
}

func (a *Archive) DeleteFromDir(dir, filename string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	articles, err := loadManifest(dir)
	if err != nil {
		return err
	}
	target, ok := FindArticle(articles, filename)
	if !ok {
		if !ValidArticleName(filename) && !ValidArticleID(filename) {
			return fmt.Errorf("invalid article filename")
		}
		target = Article{Filename: articleFileName(filename)}
	}
	if err := os.Remove(filepath.Join(dir, target.Filename)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := removePromptSession(dir, target.ID); err != nil {
		return err
	}

	kept := make([]Article, 0, len(articles))
	for _, article := range articles {
		if article.ID != target.ID && article.Filename != target.Filename {
			kept = append(kept, article)
		}
	}
	return writeCatalog(dir, kept)
}

func ValidArticleID(id string) bool {
	return articleIDPattern.MatchString(id)
}

func ValidArticleName(name string) bool {
	if name == "" || name == "index.html" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	return strings.HasSuffix(name, ".html")
}

func articleFileName(name string) string {
	if ValidArticleID(name) {
		return name + ".html"
	}
	return name
}

func FindArticle(articles []Article, key string) (Article, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Article{}, false
	}
	trimmed := strings.TrimSuffix(key, ".html")
	for _, article := range articles {
		if article.ID == key || article.ID == trimmed || article.Filename == key || article.Filename == trimmed+".html" || article.Legacy == key {
			return article, true
		}
	}
	return Article{}, false
}

func (a *Archive) EnsureArticleIDs(dir string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	articles, err := loadManifest(dir)
	if err != nil {
		return err
	}
	changed := false
	for i, article := range articles {
		next, did, err := assignArticleID(dir, articles, article)
		if err != nil {
			return err
		}
		if did {
			articles[i] = next
			changed = true
		} else {
			articles[i] = next
		}
	}
	if !changed {
		return nil
	}
	return writeCatalog(dir, articles)
}

func assignArticleID(dir string, articles []Article, article Article) (Article, bool, error) {
	changed := false
	if article.ID == "" {
		base := strings.TrimSuffix(article.Filename, ".html")
		if ValidArticleID(base) {
			article.ID = base
		} else {
			article.ID = newArticleID(dir, articles)
		}
		changed = true
	}
	want := article.ID + ".html"
	if article.Filename == want {
		return article, changed, nil
	}
	if article.Filename != "" && !legacyNamePattern.MatchString(article.Filename) {
		return article, changed, nil
	}
	if article.Filename != "" {
		oldPath := filepath.Join(dir, article.Filename)
		newPath := filepath.Join(dir, want)
		if _, err := os.Stat(newPath); os.IsNotExist(err) {
			if err := os.Rename(oldPath, newPath); err != nil && !os.IsNotExist(err) {
				return article, changed, err
			}
		}
		if article.Legacy == "" {
			article.Legacy = article.Filename
		}
	}
	article.Filename = want
	return article, true, nil
}

func newArticleID(dir string, articles []Article) string {
	used := map[string]bool{}
	for _, article := range articles {
		if article.ID != "" {
			used[article.ID] = true
		}
		used[strings.TrimSuffix(article.Filename, ".html")] = true
	}
	for i := 0; i < 20; i++ {
		var raw [6]byte
		if _, err := rand.Read(raw[:]); err != nil {
			break
		}
		id := hex.EncodeToString(raw[:])
		if used[id] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, id+".html")); os.IsNotExist(err) {
			return id
		}
	}
	return hex.EncodeToString([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))[:12]
}

func (a *Archive) EnsureCatalog(workspace string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	dir := Dir(workspace)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	articles, err := loadManifest(dir)
	if err != nil {
		return err
	}
	return writeCatalog(dir, articles)
}

func writeCatalog(dir string, articles []Article) error {
	if articles == nil {
		articles = []Article{}
	}
	sort.SliceStable(articles, func(i, j int) bool {
		return articles[i].CreatedAt > articles[j].CreatedAt
	})
	manifest, err := json.MarshalIndent(articles, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(dir, "manifest.json"), manifest); err != nil {
		return err
	}
	index, err := RenderCatalog(articles, loadStatus(dir))
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "index.html"), index)
}

func writeStatus(dir string, status Status) error {
	if strings.TrimSpace(status.State) == "" {
		_ = os.Remove(filepath.Join(dir, "status.json"))
		return nil
	}
	status.Error = clipText(status.Error, 240)
	status.Message = clipText(status.Message, 240)
	status.RecapError = clipText(status.RecapError, 240)
	if status.Recap != nil {
		status.Recap.Changed = clipLines(status.Recap.Changed, 6, 180)
		status.Recap.Files = cleanArticleFiles(status.Recap.Files)
		status.Recap.Leftover = clipText(status.Recap.Leftover, 220)
	}
	raw, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "status.json"), raw)
}

func loadStatus(dir string) Status {
	raw, err := os.ReadFile(filepath.Join(dir, "status.json"))
	if err != nil {
		return Status{}
	}
	var status Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return Status{}
	}
	return status
}

const (
	nextPromptFile  = "next-prompt.txt"
	nextPromptLimit = 32 << 10
)

func ReadNextPrompt(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, nextPromptFile))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(raw), nil
}

func WriteNextPrompt(dir, text string) error {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if len(text) > nextPromptLimit {
		return fmt.Errorf("prompt is too long")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, nextPromptFile)
	if strings.TrimSpace(text) == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return atomicWrite(path, []byte(text))
}

type PromptTurn struct {
	Original string `json:"original"`
	Revised  string `json:"revised"`
}

type PromptSession struct {
	Prompt string       `json:"prompt"`
	Chat   []PromptTurn `json:"chat"`
}

const promptSessionDir = "revise"

func ReadPromptSession(dir, articleID string) (PromptSession, error) {
	empty := PromptSession{Chat: []PromptTurn{}}
	if !ValidArticleID(articleID) {
		return empty, nil
	}
	raw, err := os.ReadFile(promptSessionPath(dir, articleID))
	if err != nil {
		if os.IsNotExist(err) {
			return empty, nil
		}
		return empty, err
	}
	var session PromptSession
	if err := json.Unmarshal(raw, &session); err != nil {
		return empty, nil
	}
	if session.Chat == nil {
		session.Chat = []PromptTurn{}
	}
	return session, nil
}

func WritePromptSession(dir, articleID, prompt string) (PromptSession, error) {
	session, err := ReadPromptSession(dir, articleID)
	if err != nil {
		return PromptSession{Chat: []PromptTurn{}}, err
	}
	if !ValidArticleID(articleID) {
		return session, fmt.Errorf("invalid article id")
	}
	session.Prompt = prompt
	if err := writePromptSession(dir, articleID, session); err != nil {
		return session, err
	}
	return session, nil
}

func AppendPromptSession(dir, articleID, prompt string, turn PromptTurn) (PromptSession, error) {
	session, err := ReadPromptSession(dir, articleID)
	if err != nil {
		return PromptSession{Chat: []PromptTurn{}}, err
	}
	if !ValidArticleID(articleID) {
		return session, fmt.Errorf("invalid article id")
	}
	session.Prompt = prompt
	session.Chat = append(session.Chat, turn)
	if len(session.Chat) > 20 {
		session.Chat = session.Chat[len(session.Chat)-20:]
	}
	if err := writePromptSession(dir, articleID, session); err != nil {
		return session, err
	}
	return session, nil
}

func writePromptSession(dir, articleID string, session PromptSession) error {
	if session.Chat == nil {
		session.Chat = []PromptTurn{}
	}
	raw, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, promptSessionDir), 0o755); err != nil {
		return err
	}
	return atomicWrite(promptSessionPath(dir, articleID), raw)
}

func promptSessionPath(dir, articleID string) string {
	return filepath.Join(dir, promptSessionDir, articleID+".json")
}

func removePromptSession(dir, articleID string) error {
	if !ValidArticleID(articleID) {
		return nil
	}
	if err := os.Remove(promptSessionPath(dir, articleID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func ArticleContext(dir, key string) (string, string, error) {
	articles, err := loadManifest(dir)
	if err != nil {
		return "", "", err
	}
	article, ok := FindArticle(articles, key)
	if !ok {
		return "", "", fmt.Errorf("article not found")
	}
	raw, err := os.ReadFile(filepath.Join(dir, article.Filename))
	if err != nil {
		return "", "", err
	}
	page := string(raw)
	title := article.Title
	if extracted := firstTagText(page, "h1"); extracted != "" {
		title = extracted
	}
	body := page
	if start := strings.Index(page, `<article class="explain">`); start >= 0 {
		body = page[start:]
		if end := strings.Index(body, "</article>"); end >= 0 {
			body = body[:end]
		}
	}
	return title, strings.TrimSpace(stripTags(body)), nil
}

func firstTagText(page, tag string) string {
	open := "<" + tag
	start := strings.Index(page, open)
	if start < 0 {
		return ""
	}
	gt := strings.Index(page[start:], ">")
	if gt < 0 {
		return ""
	}
	rest := page[start+gt+1:]
	end := strings.Index(rest, "</"+tag+">")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(stripTags(rest[:end]))
}

func ReadCatalog(dir string) ([]Article, Status, error) {
	articles, err := loadManifest(dir)
	if err != nil {
		return nil, Status{}, err
	}
	return articles, loadStatus(dir), nil
}

func loadManifest(dir string) ([]Article, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return scanArticles(dir)
		}
		return nil, err
	}
	var articles []Article
	if err := json.Unmarshal(raw, &articles); err != nil {
		return scanArticles(dir)
	}
	if articles == nil {
		return []Article{}, nil
	}
	return articles, nil
}

func scanArticles(dir string) ([]Article, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var articles []Article
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == "index.html" || !strings.HasSuffix(name, ".html") {
			continue
		}
		id := ""
		if ValidArticleID(strings.TrimSuffix(name, ".html")) {
			id = strings.TrimSuffix(name, ".html")
		}
		articles = append(articles, Article{
			ID:        id,
			Filename:  name,
			Title:     strings.TrimSuffix(name, ".html"),
			Style:     "",
			CreatedAt: "",
		})
	}
	return articles, nil
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".spinloop-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func LatestArticle(dir string) (Article, bool) {
	articles, err := loadManifest(dir)
	if err != nil || len(articles) == 0 {
		return Article{}, false
	}
	return articles[0], true
}

func clipLines(lines []string, maxItems, maxRunes int) []string {
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, clipText(line, maxRunes))
		if len(out) >= maxItems {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cleanArticleFiles(files []string) []string {
	if len(files) == 0 {
		return nil
	}
	out := make([]string, 0, len(files))
	seen := map[string]bool{}
	for _, raw := range files {
		rel := strings.TrimSpace(raw)
		if rel == "" || seen[rel] {
			continue
		}
		out = append(out, rel)
		seen[rel] = true
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
