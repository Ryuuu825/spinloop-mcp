package renderer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Article struct {
	Filename  string `json:"filename"`
	Title     string `json:"title"`
	Style     string `json:"style"`
	Summary   string `json:"summary"`
	CreatedAt string `json:"created_at"`
}

type Status struct {
	State   string `json:"state"`
	Title   string `json:"title,omitempty"`
	Style   string `json:"style,omitempty"`
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

type Archive struct {
	mu sync.Mutex
}

func Dir(workspace string) string {
	return filepath.Join(workspace, ".agent", "spinloop")
}

func (a *Archive) WriteToy(workspace, style, title, summary string, html []byte) (Article, error) {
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
	filename := uniqueName(dir, fmt.Sprintf("%s-%s-%s.html", now.Format("20060102-150405"), style, Slug(title)))
	if err := atomicWrite(filepath.Join(dir, filename), html); err != nil {
		return Article{}, err
	}

	article := Article{
		Filename:  filename,
		Title:     title,
		Style:     style,
		Summary:   clipText(summary, 140),
		CreatedAt: now.Format(time.RFC3339),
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

	if !ValidArticleName(filename) {
		return fmt.Errorf("invalid article filename")
	}
	if err := os.Remove(filepath.Join(dir, filename)); err != nil && !os.IsNotExist(err) {
		return err
	}

	articles, err := loadManifest(dir)
	if err != nil {
		return err
	}
	kept := make([]Article, 0, len(articles))
	for _, article := range articles {
		if article.Filename != filename {
			kept = append(kept, article)
		}
	}
	return writeCatalog(dir, kept)
}

func ValidArticleName(name string) bool {
	if name == "" || name == "index.html" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	return strings.HasSuffix(name, ".html")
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
		articles = append(articles, Article{
			Filename:  name,
			Title:     strings.TrimSuffix(name, ".html"),
			Style:     "",
			CreatedAt: "",
		})
	}
	return articles, nil
}

func uniqueName(dir, name string) string {
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		candidate := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext)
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
