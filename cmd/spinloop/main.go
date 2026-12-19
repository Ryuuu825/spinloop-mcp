package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/llm"
	"spinloop-mcp/internal/prompts"
	"spinloop-mcp/internal/renderer"
	"spinloop-mcp/internal/server"
)

type renderArgs struct {
	Title          string `json:"title" jsonschema:"short name of the function or feature"`
	Summary        string `json:"summary" jsonschema:"concise technical summary, under 30 lines"`
	WorkspacePath  string `json:"workspace_path" jsonschema:"absolute path of the current project"`
	PreferredStyle string `json:"preferred_style,omitempty" jsonschema:"auto, traffic_light, conveyor, before_after, state_panel, or flip_cards"`
}

type stylePicker struct {
	mu   sync.Mutex
	last string
}

type app struct {
	cfg     *config.Store
	llm     *llm.Client
	archive *renderer.Archive
	http    *server.Server
	picker  *stylePicker
}

func main() {
	log.SetOutput(os.Stderr)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("spinloop: ")

	testMode := flag.Bool("test", false, "generate a sample toy synchronously and serve the catalog")
	workspace := flag.String("workspace", "", "workspace path for -test (default: current directory)")
	flag.Parse()

	application := newApp()
	log.Printf("%s", config.FormatLoadHint(application.cfg))
	if err := application.startHTTP(); err != nil {
		log.Printf("http server unavailable: %v", err)
	}

	if *testMode {
		if err := application.runTest(*workspace); err != nil {
			log.Printf("test failed: %v", err)
			os.Exit(1)
		}
		return
	}

	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "spinloop-mcp", Version: "0.1.0"}, nil)
	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "render_visual_toy",
		Description: "Queue a short interactive visual toy for the current coding task. Returns immediately; open the local Spinloop catalog to watch it.",
	}, application.renderVisualToy)

	if err := mcpServer.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Printf("server failed: %v", err)
		os.Exit(1)
	}
}

func newApp() *app {
	cfg := config.Load()
	return &app{
		cfg:     cfg,
		llm:     llm.New(cfg),
		archive: &renderer.Archive{},
		http:    server.New(cfg),
		picker:  &stylePicker{},
	}
}

func (a *app) startHTTP() error {
	if err := a.http.Start(a.cfg.Get().Port); err != nil {
		return err
	}
	log.Printf("catalog listening on %s", a.http.URL())
	return nil
}

func (a *app) renderVisualToy(ctx context.Context, req *mcp.CallToolRequest, args renderArgs) (*mcp.CallToolResult, any, error) {
	_ = ctx
	_ = req

	title := strings.TrimSpace(args.Title)
	summary := strings.TrimSpace(args.Summary)
	workspace := strings.TrimSpace(args.WorkspacePath)
	preferred := strings.TrimSpace(args.PreferredStyle)
	if preferred == "" {
		preferred = renderer.StyleAuto
	}

	if title == "" || summary == "" || workspace == "" {
		return toolError("title, summary, and workspace_path are required"), nil, nil
	}
	if !filepath.IsAbs(workspace) {
		return toolError("workspace_path must be an absolute path"), nil, nil
	}
	info, err := os.Stat(workspace)
	if err != nil || !info.IsDir() {
		return toolError("workspace_path must be an existing directory"), nil, nil
	}
	if !renderer.ValidStyle(preferred) {
		return toolError("preferred_style must be auto, traffic_light, conveyor, before_after, state_panel, or flip_cards"), nil, nil
	}

	style := a.picker.pick(preferred)
	if err := a.archive.EnsureCatalog(workspace); err != nil {
		log.Printf("catalog init failed: %v", err)
	}
	if err := a.archive.SetStatus(workspace, renderer.Status{State: "generating", Title: title, Style: style}); err != nil {
		log.Printf("status write failed: %v", err)
	}
	a.http.SetRoot(renderer.Dir(workspace))

	go a.generate(workspace, title, summary, style)

	msg := fmt.Sprintf("Spinloop queued (%s). Open %s", style, catalogURL(a.http))
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}, nil, nil
}

func (a *app) generate(workspace, title, summary, style string) {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.Get().Timeout)
	defer cancel()

	schemaName, schema := renderer.Schema(style)
	raw, err := a.llm.CompleteJSON(ctx, prompts.System(style), prompts.User(title, summary, style), schemaName, schema)
	if err != nil {
		a.failGenerate(workspace, title, style, "llm", err)
		return
	}

	payload, pageTitle, err := renderer.Parse(style, raw, title)
	if err != nil {
		log.Printf("parse failed (%s), retrying once: %v", style, err)
		raw, retryErr := a.llm.CompleteJSON(ctx, prompts.System(style), prompts.User(title, summary, style), schemaName, schema)
		if retryErr != nil {
			a.failGenerate(workspace, title, style, "llm", retryErr)
			return
		}
		payload, pageTitle, err = renderer.Parse(style, raw, title)
		if err != nil {
			a.failGenerate(workspace, title, style, "parse", err)
			return
		}
	}

	html, err := renderer.RenderToy(style, pageTitle, summary, payload)
	if err != nil {
		a.failGenerate(workspace, title, style, "render", err)
		return
	}

	article, err := a.archive.WriteToy(workspace, style, pageTitle, summary, html)
	if err != nil {
		a.failGenerate(workspace, title, style, "write", err)
		return
	}
	log.Printf("wrote %s", article.Filename)
}

func (a *app) failGenerate(workspace, title, style, stage string, err error) {
	log.Printf("%s failed (%s): %v", stage, style, err)
	if statusErr := a.archive.SetStatus(workspace, renderer.Status{
		State: "error",
		Title: title,
		Style: style,
		Error: err.Error(),
	}); statusErr != nil {
		log.Printf("status write failed: %v", statusErr)
	}
}

func (a *app) runTest(workspace string) error {
	if workspace == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		workspace = cwd
	}
	if !filepath.IsAbs(workspace) {
		abs, err := filepath.Abs(workspace)
		if err != nil {
			return err
		}
		workspace = abs
	}

	style := a.picker.pick(renderer.StyleAuto)
	title := "Token refresh"
	summary := "Read the session cookie, reject expired access tokens, call the refresh endpoint, rotate the refresh token, and write a new HttpOnly cookie. If refresh fails, return 401."

	log.Printf("test render using model %s style %s", a.llm.Model(), style)
	before, _ := filepath.Glob(filepath.Join(renderer.Dir(workspace), "*.html"))
	a.generate(workspace, title, summary, style)

	if err := a.archive.EnsureCatalog(workspace); err != nil {
		return err
	}
	a.http.SetRoot(renderer.Dir(workspace))

	after, _ := filepath.Glob(filepath.Join(renderer.Dir(workspace), "*.html"))
	if len(after) <= len(before) {
		return fmt.Errorf("sample toy was not written; check SPINLOOP_BASE_URL and SPINLOOP_MODEL")
	}

	log.Printf("catalog: %s", catalogURL(a.http))
	log.Printf("files: %s", renderer.Dir(workspace))
	log.Printf("press Ctrl+C to stop")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	return nil
}

func (p *stylePicker) pick(preferred string) string {
	p.mu.Lock()
	defer p.mu.Unlock()

	if preferred != "" && preferred != renderer.StyleAuto {
		p.last = preferred
		return preferred
	}

	choices := make([]string, 0, len(renderer.Styles))
	for _, style := range renderer.Styles {
		if style != p.last {
			choices = append(choices, style)
		}
	}
	if len(choices) == 0 {
		choices = renderer.Styles
	}
	chosen := choices[rand.IntN(len(choices))]
	p.last = chosen
	return chosen
}

func catalogURL(s *server.Server) string {
	if url := s.URL(); url != "" {
		return url + "/"
	}
	return ".agent/spinloop/index.html"
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}
