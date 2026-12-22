# spinloop-mcp

<p align="center">
  <img src="docs/logo.svg" alt="Spinloop" width="248" height="64">
</p>

1.1.0. MIT. Notes are in `CHANGELOG.md`. Tag: `v1.1.0`.

## For humans

Spinloop is a local MCP server. While a coding agent works, it writes a short waiting note and files it in a localhost catalog.

![Catalog of session notes grouped by workspace](docs/images/catalog.png)

Open a note to read the waiting article. The right side revises the next prompt.

![Waiting note with flowchart, watch cards, and Revise panel](docs/images/article.png)

Each workspace also has a Map page for 5W1H, file connections, and Ask.

![Workspace map with 5W1H and file graph](docs/images/map.png)

```bash
make build
```

Binary: `./bin/spinloop`

Point Cursor at that binary:

```json
{
  "mcpServers": {
    "spinloop": {
      "command": "/absolute/path/to/spinloop-mcp/bin/spinloop"
    }
  }
}
```

Open the catalog at `http://127.0.0.1:7432/`. Use **Settings** to save model keys. Copy `.env.example` if you want the OpenCode models.

To try it without Cursor:

```bash
./bin/spinloop -test
```

Download a release binary from [GitHub Releases](https://github.com/Ryuuu825/spinloop-mcp/releases).

## For agents

Read this section before calling Spinloop or changing this repo.

### MCP tools

Call `render_visual_toy` after planning a function, API, logic, CI/CD, release, or architecture change. Do not edit the main code until the tool returns. Then implement immediately.

- `title`: short feature name
- `summary`: raw task handoff; a few lines is enough
- `workspace_path`: absolute path of the current project
- `files`: optional relative paths the secondary model may read

Call `notify_job_done` once when that coding job finishes.

- `title`: short name of the finished job
- `workspace_path`: absolute path of the current project
- `summary`: optional one-line result

Skip those tools for questions, explanations, reviews, docs-only edits, pure rename or typo fixes, and git commits.

The explain model returns JSON. Spinloop renders a 在做什麼 intro, a 怎麼走 flowchart, a longer 解釋 section, and optional 注意 cards. Generation is non-blocking. Notes live in `<workspace>/.agent/spinloop/` under short ids.

### Catalog

The catalog listens on `127.0.0.1:7432` by default and groups every workspace opened by a tool call. Search runs only from **Search** or Enter, and ranks notes with `qwen3-embedding-8b`.

Each workspace has a **Map** page. It reads source, shows a brief, file relationships, and excerpts. **Ask** teaches from those excerpts. Secrets, binaries, `.git`, and `.agent` stay out of the map.

Article pages keep the note on the left and a **Revise** chat on the right. Each article has its own revise session. **Revise** may use the open note as background. **Bad** rewrites the same prompt again without that background. The revised text fills the textarea. The draft autosaves. `/revise` rewrites a pasted draft with no workspace and no stored session.

`notify_job_done` shows a done banner. Catalog and article pages poll status in place. The article page then writes a short recap.

### Config

Settings load in this order. A later source wins only when the process environment does not already set the key:

1. Built-in defaults
2. `~/.config/spinloop/.env`
3. `.env` next to the binary
4. `.env` in the current working directory
5. Process environment variables

Saving **Settings** writes `~/.config/spinloop/.env`. A port change needs a restart. Cursor MCP `env` still overrides the file on the next launch.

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

Also accepted: `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET`. `.env.example` uses `claude-haiku-5-5` to explain, `deepseek-v4.1-flash` to revise, and `qwen3-embedding-8b` to embed on `https://opencode.ai/inference/go/openai/v1`.

### CI and release

GitHub Actions runs `go test ./...`, `go vet ./...`, and a build on `release/**` pushes and on pull requests into those branches. A `v*` tag from a release branch builds Linux, macOS, and Windows binaries and attaches them to the GitHub Release for that tag.
