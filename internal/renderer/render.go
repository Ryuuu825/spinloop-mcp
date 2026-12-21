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

const articleStatusSnippet = `<script>
    const articleFile = document.getElementById("article-file");
    if (articleFile) articleFile.value = location.pathname.replace(/^\//, "");
    async function refreshStatus() {
      try {
        const res = await fetch("/status.json", { cache: "no-store" });
        const mount = document.getElementById("job-status");
        if (!mount) return;
        mount.replaceChildren();
        if (!res.ok) return;
        const status = await res.json();
        if (!status || !status.state) return;
        const banner = document.createElement("article");
        banner.className = "status-banner " + status.state;
        const strong = document.createElement("strong");
        const p = document.createElement("p");
        if (status.state === "generating") {
          strong.textContent = "Writing " + (status.title || "");
          p.textContent = "The explanation is still rendering.";
        } else if (status.state === "error") {
          strong.textContent = "Could not generate " + (status.title || "");
          p.textContent = status.error || "";
        } else if (status.state === "done") {
          strong.textContent = "Primary agent finished";
          const parts = [];
          if (status.title) parts.push(status.title);
          if (status.message) parts.push(status.message);
          p.textContent = parts.join(" — ") || "The coding job is finished.";
        } else {
          return;
        }
        banner.append(strong, p);
        mount.append(banner);
      } catch (_) {}
    }
    setInterval(refreshStatus, 2000);
    refreshStatus();
  </script>`

func InjectArticleStatus(page []byte) []byte {
	html := string(page)
	if !strings.Contains(html, `id="job-status"`) {
		html = strings.Replace(html, `<main class="container">`, `<main class="container">`+"\n    "+`<div id="job-status"></div>`, 1)
	}
	html = stripStatusScripts(html)
	html = strings.Replace(html, "</body>", articleStatusSnippet+"\n</body>", 1)
	return []byte(html)
}

func stripStatusScripts(html string) string {
	for {
		start := strings.Index(html, "<script>")
		if start < 0 {
			return html
		}
		relEnd := strings.Index(html[start:], "</script>")
		if relEnd < 0 {
			return html
		}
		end := start + relEnd + len("</script>")
		if strings.Contains(html[start:end], "renderJobStatus") || strings.Contains(html[start:end], "refreshStatus") {
			html = html[:start] + html[end:]
			continue
		}
		next := strings.Index(html[end:], "<script>")
		if next < 0 {
			return html
		}
		prefix := html[:end]
		rest := stripStatusScripts(html[end:])
		return prefix + rest
	}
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
