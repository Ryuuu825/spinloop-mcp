package server

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/renderer"
	"spinloop-mcp/internal/ui"
)

const portFallbackLimit = 32

type settingsStore interface {
	Get() config.Values
	Path() string
	Save(config.Values) error
}

type Server struct {
	mu      sync.RWMutex
	root    string
	url     string
	cfg     settingsStore
	archive *renderer.Archive
}

type settingsPage struct {
	CSS      template.CSS
	Path     string
	Saved    bool
	Error    string
	BaseURL  string
	APIKey   string
	Model    string
	Timeout  int
	Port     int
	CFID     string
	CFSecret string
	LivePort int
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

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/settings" {
		s.handleSettings(w, r)
		return
	}
	if r.URL.Path == "/delete" {
		s.handleDelete(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.mu.RLock()
	root := s.root
	s.mu.RUnlock()

	if root == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(waitingPage()))
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if !safeName(name) {
		http.NotFound(w, r)
		return
	}

	if renderer.ValidArticleID(name) {
		name = name + ".html"
	}
	path := filepath.Join(root, name)
	if _, err := os.Stat(path); err != nil {
		if name == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(waitingPage()))
			return
		}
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
			page = renderer.InjectArticleStatus(page)
		}
		_, _ = w.Write(page)
		return
	}
	http.ServeFile(w, r, path)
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

	if root == "" || archive == nil {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	filename := strings.TrimSpace(r.FormValue("filename"))
	if err := archive.DeleteFromDir(root, filename); err != nil {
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
		next.Model = r.FormValue("model")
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
		CSS:      ui.CSS(),
		Path:     s.cfg.Path(),
		BaseURL:  vals.BaseURL,
		APIKey:   config.MaskSecret(vals.APIKey),
		Model:    vals.Model,
		Timeout:  vals.TimeoutSeconds(),
		Port:     vals.Port,
		CFID:     vals.CFID,
		CFSecret: config.MaskSecret(vals.CFSecret),
		LivePort: livePort,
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
    <ul><li><a href="/settings">Settings</a></li></ul>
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
    <ul><li><a href="/">Catalog</a></li></ul>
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
          <label>Model
            <input name="model" value="{{.Model}}" required autocomplete="off">
          </label>
        </div>
        <label>API key
          <input name="api_key" type="password" placeholder="{{if .APIKey}}Leave blank to keep the saved key{{else}}Optional{{end}}" autocomplete="off">
        </label>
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
