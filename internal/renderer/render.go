package renderer

import (
	"bytes"
	"embed"
	"html/template"
	"strings"
	"sync"
	"time"

	"spinloop-mcp/internal/ui"
)

//go:embed templates/*.html
var templateFS embed.FS

type Page struct {
	Title   string
	Summary string
	Body    template.HTML
}

type CatalogPage struct {
	Articles []Article
	Status   Status
}

var (
	tmplOnce sync.Once
	tmpl     *template.Template
	tmplErr  error
)

func RenderArticle(title, summary, fragment string) ([]byte, error) {
	body, err := SanitizeFragment(fragment)
	if err != nil {
		return nil, err
	}
	t, err := templates()
	if err != nil {
		return nil, err
	}
	page := Page{
		Title:   title,
		Summary: clipText(summary, 280),
		Body:    body,
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "article.html", page); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RefreshEmbeddedCSS(page []byte, css string) []byte {
	html := string(page)
	start := strings.Index(html, "<style>")
	end := strings.Index(html, "</style>")
	if start < 0 || end < 0 || end < start {
		return page
	}
	return []byte(html[:start] + "<style>" + css + html[end:])
}

func RenderCatalog(articles []Article, status Status) ([]byte, error) {
	t, err := templates()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "index.html", CatalogPage{Articles: articles, Status: status}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func templates() (*template.Template, error) {
	tmplOnce.Do(func() {
		tmpl, tmplErr = template.New("spinloop").Funcs(template.FuncMap{
			"styleLabel": styleLabel,
			"formatTime": formatTime,
			"css":        ui.CSS,
		}).ParseFS(templateFS, "templates/*.html")
	})
	return tmpl, tmplErr
}

func formatTime(raw string) string {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.Format("Jan 2, 15:04")
}

func styleLabel(style string) string {
	switch style {
	case "", "article":
		return "Explanation"
	case "traffic_light":
		return "Traffic Light"
	case "conveyor":
		return "Conveyor"
	case "before_after":
		return "Before / After"
	case "state_panel":
		return "State Panel"
	case "flip_cards":
		return "Flip Cards"
	default:
		return style
	}
}
