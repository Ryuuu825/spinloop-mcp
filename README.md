# spinloop-mcp

Local MCP server that turns a short coding handoff into an explanation page and files it in a localhost catalog.

The primary coding agent only passes a title, a brief summary, the workspace path, and optional file paths. A secondary model writes the article. Generation is non-blocking.

## Build

```bash
make build
```

Binary: `./bin/spinloop`

## Configure the binary

The process reads settings in this order, later sources win only when the process environment does not already set the key:

1. Built-in defaults
2. `~/.config/spinloop/.env`
3. `.env` next to the binary
4. `.env` in the current working directory
5. Process environment variables

You can also open the catalog and use **Settings**. Saving writes `~/.config/spinloop/.env` and applies the new model settings immediately. A port change needs a restart. Values injected by Cursor MCP `env` still override the file on the next launch.

Copy `.env.example` if you want a project file.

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
- `files`: optional relative paths the secondary model may read

Tool: `notify_job_done`

- `title`: short name of the finished job
- `workspace_path`: absolute path of the current project
- `summary`: optional one-line result

Call this when the primary coding agent finishes. Spinloop shows a "Primary agent finished" banner on the catalog and article pages, with the job title underneath. Those pages poll the catalog JSON and update the banner in place.

Each project keeps its notes in `<workspace>/.agent/spinloop/`. The catalog groups every workspace that has been opened by a tool call, so several projects can stay visible at the same time.

Article pages keep the explanation on the left and a **Next prompt** chat on the right. **Revise** sends the draft plus the open article title and context to the secondary model. The chat then shows both the original sentences and the revised sentences. The rewritten prompt is saved to `<workspace>/.agent/spinloop/next-prompt.txt` for the next primary chat. Save stores the current text. Copy puts the latest revised text on the clipboard.

Optional env: `SPINLOOP_BASE_URL`, `SPINLOOP_API_KEY`, `SPINLOOP_MODEL`, `SPINLOOP_TIMEOUT` (seconds, default 120), `SPINLOOP_PORT` (default 7432), `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET`.
