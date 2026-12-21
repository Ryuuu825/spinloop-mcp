package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"spinloop-mcp/internal/config"
	"spinloop-mcp/internal/llm"
	"spinloop-mcp/internal/prompts"
	"spinloop-mcp/internal/renderer"
	"spinloop-mcp/internal/server"
)

const articleStyle = "article"

type renderArgs struct {
	Title         string   `json:"title" jsonschema:"short name of the function or feature"`
	Summary       string   `json:"summary" jsonschema:"raw task handoff from the coding agent; a short summary is enough"`
	WorkspacePath string   `json:"workspace_path" jsonschema:"absolute path of the current project"`
	Files         []string `json:"files,omitempty" jsonschema:"optional relative file paths the secondary model may read for context"`
}

type doneArgs struct {
	Title         string `json:"title" jsonschema:"short name of the finished job"`
	WorkspacePath string `json:"workspace_path" jsonschema:"absolute path of the current project"`
	Summary       string `json:"summary,omitempty" jsonschema:"optional one-line result for the notification"`
}

type app struct {
	cfg     *config.Store
	llm     *llm.Client
	archive *renderer.Archive
	http    *server.Server
}

func main() {
	log.SetOutput(os.Stderr)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("spinloop: ")

	testMode := flag.Bool("test", false, "generate a sample explanation synchronously and serve the catalog")
	workspace := flag.String("workspace", "", "workspace path for -test (default: current directory)")
	flag.Parse()

	application := newApp()
	log.Printf("%s", config.FormatLoadHint(application.cfg))
	if err := application.startHTTP(); err != nil {
		log.Printf("http server unavailable: %v", err)
	}
	if cwd, err := os.Getwd(); err == nil {
		application.bindWorkspace(cwd)
	}

	if *testMode {
		if err := application.runTest(*workspace); err != nil {
			log.Printf("test failed: %v", err)
			os.Exit(1)
		}
		return
	}

	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "spinloop-mcp", Version: "0.2.0"}, nil)
	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "render_visual_toy",
		Description: "Queue a short explanation page for the current coding task. Pass a brief summary; the secondary model writes the article. Returns immediately; open the local Spinloop catalog to read it.",
	}, application.renderVisualToy)
	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "notify_job_done",
		Description: "Tell Spinloop the primary coding agent finished. Shows a done banner on the catalog page.",
	}, application.notifyJobDone)

	if err := mcpServer.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Printf("server failed: %v", err)
		os.Exit(1)
	}
}

func newApp() *app {
	cfg := config.Load()
	application := &app{
		cfg:     cfg,
		llm:     llm.New(cfg),
		archive: &renderer.Archive{},
		http:    server.New(cfg),
	}
	application.http.SetArchive(application.archive)
	application.http.SetReviser(reviseClient{application.llm})
	application.http.SetEmbedder(application.llm)
	application.http.SetTutor(application.llm)
	return application
}

type reviseClient struct {
	*llm.Client
}

func (c reviseClient) CompleteText(ctx context.Context, system, user string) (string, error) {
	return c.CompleteRevise(ctx, system, user)
}

func (a *app) bindWorkspace(workspace string) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return
	}
	if err := a.archive.EnsureCatalog(abs); err != nil {
		log.Printf("catalog init failed: %v", err)
	}
	if err := config.RegisterWorkspace(abs); err != nil {
		log.Printf("workspace register failed: %v", err)
	}
	a.http.SetRoot(renderer.Dir(abs))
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

	if err := a.archive.EnsureCatalog(workspace); err != nil {
		log.Printf("catalog init failed: %v", err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		log.Printf("workspace register failed: %v", err)
	}
	if err := a.archive.SetStatus(workspace, renderer.Status{State: "generating", Title: title, Style: articleStyle}); err != nil {
		log.Printf("status write failed: %v", err)
	}
	a.http.SetRoot(renderer.Dir(workspace))

	go a.generate(workspace, title, summary, args.Files)

	msg := fmt.Sprintf("Spinloop queued. Open %s", catalogURL(a.http))
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}, nil, nil
}

func (a *app) notifyJobDone(ctx context.Context, req *mcp.CallToolRequest, args doneArgs) (*mcp.CallToolResult, any, error) {
	_ = ctx
	_ = req

	title := strings.TrimSpace(args.Title)
	workspace := strings.TrimSpace(args.WorkspacePath)
	summary := strings.TrimSpace(args.Summary)
	if title == "" || workspace == "" {
		return toolError("title and workspace_path are required"), nil, nil
	}
	if !filepath.IsAbs(workspace) {
		return toolError("workspace_path must be an absolute path"), nil, nil
	}
	info, err := os.Stat(workspace)
	if err != nil || !info.IsDir() {
		return toolError("workspace_path must be an existing directory"), nil, nil
	}

	if err := a.archive.EnsureCatalog(workspace); err != nil {
		log.Printf("catalog init failed: %v", err)
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		log.Printf("workspace register failed: %v", err)
	}
	status := renderer.Status{State: "done", Title: title, Style: articleStyle, Message: summary, RecapState: "generating"}
	if err := a.archive.SetStatus(workspace, status); err != nil {
		return toolError("could not write done status"), nil, nil
	}
	a.http.SetRoot(renderer.Dir(workspace))
	go a.generateRecap(workspace, title, summary)

	msg := fmt.Sprintf("Spinloop noticed the job is done. Open %s", catalogURL(a.http))
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}, nil, nil
}

func (a *app) generateRecap(workspace, title, summary string) {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.Get().Timeout)
	defer cancel()

	dir := renderer.Dir(workspace)
	articleTitle := ""
	fileList := []string{}
	if article, ok := renderer.LatestArticle(dir); ok {
		articleTitle = article.Title
		fileList = article.Files
	}
	excerpts, _ := renderer.ReadContext(workspace, fileList)
	diff := renderer.WorkspaceDiff(workspace)

	raw, err := a.llm.CompleteJSON(ctx, prompts.RecapSystem(), prompts.RecapUser(title, summary, articleTitle, excerpts, diff), "job_recap", renderer.RecapSchema())
	if err != nil {
		a.failRecap(workspace, title, summary, err)
		return
	}
	recap, err := renderer.ParseRecap(raw)
	if err != nil {
		log.Printf("recap parse failed, retrying once: %v", err)
		raw, retryErr := a.llm.CompleteJSON(ctx, prompts.RecapSystem(), prompts.RecapRetryUser(title, summary, articleTitle, excerpts, diff, raw), "job_recap", renderer.RecapSchema())
		if retryErr != nil {
			a.failRecap(workspace, title, summary, retryErr)
			return
		}
		recap, err = renderer.ParseRecap(raw)
		if err != nil {
			a.failRecap(workspace, title, summary, err)
			return
		}
	}
	if !a.recapStillCurrent(workspace, title) {
		return
	}
	if err := a.archive.SetStatus(workspace, renderer.Status{
		State:      "done",
		Title:      title,
		Style:      articleStyle,
		Message:    summary,
		RecapState: "ready",
		Recap:      &recap,
	}); err != nil {
		log.Printf("recap status write failed: %v", err)
	}
}

func (a *app) failRecap(workspace, title, summary string, err error) {
	log.Printf("recap failed: %v", err)
	if !a.recapStillCurrent(workspace, title) {
		return
	}
	if statusErr := a.archive.SetStatus(workspace, renderer.Status{
		State:      "done",
		Title:      title,
		Style:      articleStyle,
		Message:    summary,
		RecapState: "error",
		RecapError: err.Error(),
	}); statusErr != nil {
		log.Printf("recap status write failed: %v", statusErr)
	}
}

func (a *app) recapStillCurrent(workspace, title string) bool {
	_, status, err := renderer.ReadCatalog(renderer.Dir(workspace))
	if err != nil {
		return false
	}
	return status.State == "done" && status.Title == title && status.RecapState == "generating"
}

func (a *app) generate(workspace, title, summary string, files []string) {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.Get().Timeout)
	defer cancel()

	excerpts, used := renderer.ReadContext(workspace, files)
	raw, err := a.llm.CompleteJSON(ctx, prompts.System(), prompts.User(title, summary, excerpts), "waiting_note", prompts.NoteSchema())
	if err != nil {
		a.failGenerate(workspace, title, "llm", err)
		return
	}

	html, err := renderNote(title, summary, raw, used)
	if err != nil {
		log.Printf("render failed, retrying once: %v", err)
		raw, retryErr := a.llm.CompleteJSON(ctx, prompts.System(), prompts.RetryUser(title, summary, excerpts, raw), "waiting_note", prompts.NoteSchema())
		if retryErr != nil {
			a.failGenerate(workspace, title, "llm", retryErr)
			return
		}
		html, err = renderNote(title, summary, raw, used)
		if err != nil {
			a.failGenerate(workspace, title, "render", err)
			return
		}
	}

	article, err := a.archive.WriteToyFiles(workspace, articleStyle, title, summary, html, used)
	if err != nil {
		a.failGenerate(workspace, title, "write", err)
		return
	}
	go a.http.IndexArticle(workspace, article)
	log.Printf("wrote %s", article.Filename)
}

func renderNote(title, summary, raw string, files []string) ([]byte, error) {
	fragment, err := renderer.NoteFragment(raw)
	if err != nil {
		return nil, err
	}
	return renderer.RenderArticleFiles(title, summary, fragment, files)
}

func (a *app) failGenerate(workspace, title, stage string, err error) {
	log.Printf("%s failed: %v", stage, err)
	if statusErr := a.archive.SetStatus(workspace, renderer.Status{
		State: "error",
		Title: title,
		Style: articleStyle,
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

	title := "Token refresh"
	summary := "Read the session cookie, reject expired access tokens, call the refresh endpoint, rotate the refresh token, and write a new HttpOnly cookie. If refresh fails, return 401."

	log.Printf("test render using explain model %s", a.llm.Model())
	before, _ := filepath.Glob(filepath.Join(renderer.Dir(workspace), "*.html"))
	a.generate(workspace, title, summary, nil)

	if err := a.archive.EnsureCatalog(workspace); err != nil {
		return err
	}
	if err := config.RegisterWorkspace(workspace); err != nil {
		return err
	}
	a.http.SetRoot(renderer.Dir(workspace))

	after, _ := filepath.Glob(filepath.Join(renderer.Dir(workspace), "*.html"))
	if len(after) <= len(before) {
		return fmt.Errorf("sample explanation was not written; check SPINLOOP_BASE_URL and SPINLOOP_EXPLAIN_MODEL")
	}

	log.Printf("catalog: %s", catalogURL(a.http))
	log.Printf("files: %s", renderer.Dir(workspace))
	log.Printf("press Ctrl+C to stop")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	return nil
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
