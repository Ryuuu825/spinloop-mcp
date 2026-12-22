# Changelog

## 1.1.0

- GitHub Actions runs tests, vet, and a build on pushes and pull requests.
- Pushing a `v*` tag builds Linux, macOS, and Windows binaries and attaches them to the GitHub Release for that tag.

## 1.0.0

Local MCP server and localhost catalog for coding handoffs.

- `render_visual_toy` queues a waiting note. The explain model returns JSON, and Spinloop renders a short 在做什麼 intro, a 怎麼走 flowchart, a longer 解釋 section, and optional 注意 cards.
- `notify_job_done` shows a done banner on the catalog and article pages. Those pages poll status in place, then write a short recap of files touched, what changed, and anything leftover.
- Notes live in `<workspace>/.agent/spinloop/` under short ids. The catalog groups every opened workspace and can remove an article.
- Catalog search ranks notes with `qwen3-embedding-8b` and still matches titles, summaries, workspaces, and file paths. Search runs only from the Search button or Enter.
- Each workspace has a Map page with a project brief, file relationships, and source excerpts. Ask teaches from the matching excerpts. Markdown and code are rendered with local marked and DOMPurify. Mermaid is local too.
- Article pages keep a per-note revise session. Revise can use the open note as background. Bad rewrites the same prompt again without that background, and the revised text fills the textarea. The draft autosaves. `/revise` rewrites a pasted draft with no workspace and no stored session.
- Settings are read from built-in defaults, then `~/.config/spinloop/.env`, a binary `.env`, a working-directory `.env`, and finally the process environment. The catalog Settings page writes the user file.
