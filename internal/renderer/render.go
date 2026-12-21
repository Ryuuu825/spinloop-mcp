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
	Files   []string
}

type CatalogPage struct {
	Articles []Article
	Status   Status
	Groups   []WorkspaceGroup
}

type WorkspaceGroup struct {
	ID       string
	Name     string
	Path     string
	Articles []Article
	Status   Status
}

var (
	tmplOnce sync.Once
	tmpl     *template.Template
	tmplErr  error
)

func RenderArticle(title, summary, fragment string) ([]byte, error) {
	return RenderArticleFiles(title, summary, fragment, nil)
}

func RenderArticleFiles(title, summary, fragment string, files []string) ([]byte, error) {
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
		Files:   cleanArticleFiles(files),
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "article.html", page); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const articleStatusSnippet = `<script>
    const articleFile = document.getElementById("article-file");
    const articleWorkspace = document.getElementById("article-workspace");
    const pathParts = location.pathname.split("/").filter(Boolean);
    if (articleFile) articleFile.value = (pathParts[pathParts.length - 1] || "").replace(/\.html$/, "");
    if (articleWorkspace && pathParts[0] === "w") articleWorkspace.value = pathParts[1] || "";
    const statusURL = (pathParts[0] === "w" && pathParts[1]) ? "/w/" + pathParts[1] + "/status.json" : "/status.json";
    function renderJobStatus(status) {
      const mount = document.getElementById("job-status");
      if (!mount) return;
      mount.replaceChildren();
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
      if (status.state === "done") mount.append(renderRecap(status));
    }
    function renderRecap(status) {
      const card = document.createElement("article");
      card.className = "job-recap";
      const heading = document.createElement("h2");
      heading.textContent = "Recap";
      card.append(heading);
      if (status.recap_state === "generating") {
        const p = document.createElement("p");
        p.className = "muted";
        p.textContent = "Writing a short recap of what landed.";
        card.append(p);
        return card;
      }
      if (status.recap_state === "error") {
        const p = document.createElement("p");
        p.className = "muted";
        p.textContent = status.recap_error || "Could not write the recap.";
        card.append(p);
        return card;
      }
      const recap = status.recap || {};
      const changed = recap.changed || [];
      if (changed.length) {
        const list = document.createElement("ul");
        changed.forEach(function (line) {
          const item = document.createElement("li");
          item.textContent = line;
          list.append(item);
        });
        card.append(list);
      }
      const files = recap.files || [];
      if (files.length) {
        const filesWrap = document.createElement("p");
        filesWrap.className = "job-recap-files";
        filesWrap.textContent = files.join(" · ");
        card.append(filesWrap);
      }
      if (recap.leftover) {
        const leftover = document.createElement("p");
        leftover.className = "job-recap-leftover";
        leftover.textContent = recap.leftover;
        card.append(leftover);
      }
      if (!changed.length && !files.length && !recap.leftover) {
        const p = document.createElement("p");
        p.className = "muted";
        p.textContent = "No recap yet.";
        card.append(p);
      }
      return card;
    }
    async function refreshStatus() {
      try {
        const res = await fetch(statusURL, { cache: "no-store" });
        if (!res.ok) {
          renderJobStatus(null);
          return;
        }
        renderJobStatus(await res.json());
      } catch (_) {}
    }
    setInterval(refreshStatus, 2000);
    refreshStatus();
  </script>`

func RefreshEmbeddedCSS(page []byte, css string) []byte {
	html := string(page)
	start := strings.Index(html, "<style>")
	end := strings.Index(html, "</style>")
	if start < 0 || end < 0 || end < start {
		return page
	}
	return []byte(html[:start] + "<style>" + css + html[end:])
}

func InjectArticleStatus(page []byte) []byte {
	html := string(page)
	if !strings.Contains(html, `id="job-status"`) {
		html = strings.Replace(html, `<main class="container">`, `<main class="container">`+"\n    "+`<div id="job-status"></div>`, 1)
	}
	if !strings.Contains(html, `id="article-workspace"`) {
		html = strings.Replace(html, `<input type="hidden" name="filename" id="article-file">`, `<input type="hidden" name="workspace" id="article-workspace"><input type="hidden" name="filename" id="article-file">`, 1)
	}
	html = stripStatusScripts(html)
	html = strings.Replace(html, "</body>", articleStatusSnippet+"\n</body>", 1)
	html = EnsureMermaid(html)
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
		if strings.Contains(html[start:end], "renderJobStatus") {
			html = html[:start] + html[end:]
			continue
		}
		next := strings.Index(html[end:], "<script>")
		if next < 0 {
			return html
		}
		// Keep non-status scripts and continue scanning after them.
		prefix := html[:end]
		rest := stripStatusScripts(html[end:])
		return prefix + rest
	}
}

func RenderCatalog(articles []Article, status Status) ([]byte, error) {
	return renderCatalogPage(CatalogPage{Articles: articles, Status: status})
}

func RenderGroupedCatalog(groups []WorkspaceGroup) ([]byte, error) {
	return renderCatalogPage(CatalogPage{Groups: groups})
}

func RenderRevisePage() ([]byte, error) {
	t, err := templates()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "revise.html", nil); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderMapPage(page any) ([]byte, error) {
	t, err := templates()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "map.html", page); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderCatalogPage(page CatalogPage) ([]byte, error) {
	t, err := templates()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "index.html", page); err != nil {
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
