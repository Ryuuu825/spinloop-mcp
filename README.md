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

Optional env: `SPINLOOP_BASE_URL`, `SPINLOOP_API_KEY`, `SPINLOOP_MODEL`, `SPINLOOP_TIMEOUT` (seconds, default 120), `SPINLOOP_PORT` (default 7432), `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET`.
