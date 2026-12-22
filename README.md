# spinloop-mcp

1.1.0. Licensed under MIT. Release notes are in `CHANGELOG.md`. This release lives on `release/1.1.0` and is tagged `v1.1.0`.

Local MCP server that turns a short coding handoff into an explanation page and files it in a localhost catalog. The explain model returns a short JSON waiting note. Spinloop renders it as a 在做什麼 intro, a 怎麼走 flowchart, a longer 解釋 section, and optional 注意 cards.

The primary coding agent only passes a title, a brief summary, the workspace path, and optional file paths. A secondary model writes the article. Generation is non-blocking.

## Build

```bash
make build
```

Binary: `./bin/spinloop`

GitHub Actions runs `go test ./...`, `go vet ./...`, and a build on `release/**` pushes and on pull requests into those branches. Pushing a `v*` tag from a release branch builds Linux, macOS, and Windows binaries and attaches them to the GitHub Release for that tag.

## Configure the binary

The process reads settings in this order, later sources win only when the process environment does not already set the key:

1. Built-in defaults
2. `~/.config/spinloop/.env`
3. `.env` next to the binary
4. `.env` in the current working directory
5. Process environment variables

You can also open the catalog and use **Settings**. Saving writes `~/.config/spinloop/.env` and applies the new model settings immediately. A port change needs a restart. Values injected by Cursor MCP `env` still override the file on the next launch.

Copy `.env.example` if you want the OpenCode models in a project file. With no settings file and no process environment, the binary uses these defaults:

| Key | Default |
| --- | --- |
| `SPINLOOP_BASE_URL` | `http://localhost:11434/v1` |
| `SPINLOOP_API_KEY` | `local` |
| `SPINLOOP_MODEL` | `qwen4-35b-a3b` |
| `SPINLOOP_EXPLAIN_MODEL` | same as `SPINLOOP_MODEL` |
| `SPINLOOP_REVISE_MODEL` | same as `SPINLOOP_MODEL` |
| `SPINLOOP_EMBED_MODEL` | `qwen3-embedding-8b` |
| `SPINLOOP_TIMEOUT` | `120` |
| `SPINLOOP_PORT` | `7432` |

`.env.example` sets the explain model to `claude-haiku-5-5`, the revise model to `deepseek-v4.1-flash`, and the embed model to `qwen3-embedding-8b` on `https://opencode.ai/inference/go/openai/v1`.

## Verify without Cursor

```bash
./bin/spinloop -test
```

Then open the printed catalog URL.

## Cursor MCP

```json
{
  "mcpServers": {
    "spinloop": {
      "command": "/absolute/path/to/spinloop-mcp/bin/spinloop"
    }
  }
}
```

Tool: `render_visual_toy`

- `title`: short name of the function or feature
- `summary`: raw task handoff; a short summary is enough
- `workspace_path`: absolute path of the current project
- `files`: optional relative paths the secondary model may read. The article lists the files that were actually read.

Tool: `notify_job_done`

- `title`: short name of the finished job
- `workspace_path`: absolute path of the current project
- `summary`: optional one-line result

Call this when the primary coding agent finishes. Spinloop shows a "Primary agent finished" banner on the catalog and article pages, with the job title underneath. Those pages poll the catalog JSON and update the banner in place. The article page then writes a short recap: files touched, what changed, and anything leftover.

Each project keeps its notes in `<workspace>/.agent/spinloop/`. The catalog groups every workspace that has been opened by a tool call, so several projects can stay visible at the same time. Catalog search uses `qwen3-embedding-8b` to rank notes by meaning, and still matches titles, summaries, workspaces, and file paths. Search runs only when you click **Search** or press Enter.

Each workspace panel on the catalog has a **Map** link. That page reads the workspace source, shows a short project brief, how the files connect, and real excerpts. **Ask** searches those excerpts and lets the explain model teach from the matching source. Secrets, binaries, `.git`, and `.agent` stay out of the map. `/map` still opens the current workspace as a fallback.

Article pages keep the explanation on the left and a **Revise** chat on the right. Each article has its own revise session: draft and chat stay with that note, and older sessions from other articles stay hidden. The catalog also has a separate **Revise** page at `/revise`. That page rewrites the draft you paste there, and it may expand a terse draft a little. It does not use a workspace or article, and it does not store a revise chat session. **Revise** keeps the same request. On an article, the open note is only a reference when the draft points at it; the model does not invent a new task from the article. **Bad** sits beside **Revise** and rewrites the prompt again without the article background. The article chat then shows both the original sentences and the revised sentences. The draft autosaves. Copy puts the latest revised text on the clipboard.

Optional env: `SPINLOOP_BASE_URL`, `SPINLOOP_API_KEY`, `SPINLOOP_MODEL`, `SPINLOOP_EXPLAIN_MODEL`, `SPINLOOP_REVISE_MODEL`, `SPINLOOP_EMBED_MODEL`, `SPINLOOP_TIMEOUT` (seconds, default 120), `SPINLOOP_PORT` (default 7432), `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET`. `SPINLOOP_EXPLAIN_MODEL` writes the article and the done recap. `SPINLOOP_REVISE_MODEL` rewrites the draft. Either one falls back to `SPINLOOP_MODEL` when unset. `SPINLOOP_EMBED_MODEL` ranks catalog search and defaults to `qwen3-embedding-8b`.
