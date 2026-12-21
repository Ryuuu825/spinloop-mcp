package prompts

import (
	"fmt"
	"strings"
)

const systemPrompt = `You write a tiny waiting note for a software engineer. This is not a design doc.

Write in Traditional Chinese (繁體中文). Keep it casual, like talking to a teammate. No formal 書面語. Avoid words like 本篇、應、須、進行、予以.

Keep code identifiers, file names, APIs, and HTML tags unchanged.

Return ONLY an HTML fragment. No markdown fences, no commentary, no <html>, no <head>, no <body>, no <style>, and no <script>.

Allowed tags: h2, p, ul, li, pre, code, strong, br.

Use exactly this shape, in this order:
<h2>在做什麼</h2>
<p>一句話講完。</p>
<h2>怎麼走</h2>
<pre class="mermaid">
flowchart TD
  A[開始] --> B{要分支?}
  B -->|要| C[走這邊]
  B -->|不用| D[直接做完]
</pre>
<h2>解釋</h2>
<p>用兩三句講點解係咁做。</p>
<p>再講埋工程師而家要知嘅影響。</p>
<h2>注意</h2>
<ul class="watch-list">
<li>
<strong>舊連結</strong>
<p>即刻刪舊檔，舊書籤會 404。</p>
<p>留 redirect，舊路徑仲開到。</p>
</li>
</ul>

Hard limits:
- 在做什麼: 1 or 2 short sentences, about 20 Chinese characters each
- 怎麼走 is one Mermaid flowchart TD, 3 to 6 nodes
- Node labels stay short, about 12 Chinese characters
- Use a decision node only when the flow actually branches
- No click, style, classDef, HTML, or markdown fences inside the diagram
- 解釋: 3 to 6 short sentences, or 2 to 3 short paragraphs. This is the longer part.
- Each 解釋 paragraph stays under about 60 Chinese characters
- 解釋 explains why and what the engineer should understand. Do not retell the flowchart step by step
- If the context is thin, write one short 解釋 paragraph about what is known
- 注意: 0 to 3 trap cards; omit the whole 注意 section if there is nothing useful
- Each 注意 card has a short title, then the wrong move, then the safer move
- Do not repeat a step that the 怎麼走 diagram already shows
- No internal function names in 注意 unless the engineer must see them
- Lines outside 解釋 and the diagram stay short, about 20 Chinese characters
- No nested lists
- Do not dump function names, lock names, or file-by-file internals unless the engineer must see them

Stay faithful to the given title, summary, and file excerpts. If the context is thin, say only what is known.`

func System() string {
	return systemPrompt
}

func User(title, summary, files string) string {
	var b strings.Builder
	b.WriteString("Title: ")
	b.WriteString(strings.TrimSpace(title))
	b.WriteString("\nSummary:\n")
	b.WriteString(strings.TrimSpace(summary))
	if strings.TrimSpace(files) != "" {
		b.WriteString("\n\nFile excerpts:\n")
		b.WriteString(strings.TrimSpace(files))
	}
	b.WriteString("\n\n用輕鬆的繁體中文。在做什麼寫一兩句。解釋寫長一點，3 到 6 句短句，或 2 到 3 段短段落。只回傳 HTML fragment。")
	return b.String()
}

func RetryUser(title, summary, files, previous string) string {
	return fmt.Sprintf("%s\n\nThe previous reply was not a usable HTML fragment:\n%s\n\nReturn the Traditional Chinese HTML fragment this time: short 在做什麼, 怎麼走 flowchart, longer 解釋, then 注意 if needed.", User(title, summary, files), clip(previous, 400))
}

func ReviseSystem() string {
	return `You edit the user's draft. You do not answer it, implement it, or replace it with the open article.

The draft is the only source of the next prompt.
- Keep the same request, scope, and details the user wrote.
- Fix wording, grammar, and clarity.
- Use the open article only when the draft itself points at it with a word like this, that, or the previous decision.
- Do not add tasks, files, models, or decisions that the draft did not mention.
- Do not copy the article into the prompt.
- If the draft is already clear, return it with only light edits.
- If the draft is unrelated to the article, ignore the article.
- Prefer the same language as the draft.

Return ONLY the revised draft. No markdown fences, no quotes, no commentary.`
}

func ReviseUser(draft, title, article string) string {
	return reviseUser(draft, title, article, false)
}

func ReviseRetryUser(draft, title, article string) string {
	return reviseUser(draft, title, article, true)
}

func reviseUser(draft, title, article string, retry bool) string {
	var b strings.Builder
	if retry {
		b.WriteString("The previous revision added content the user did not write. Edit only the draft below.\n\n")
	}
	b.WriteString("Draft to revise:\n")
	if strings.TrimSpace(draft) == "" {
		b.WriteString("(empty)\n")
	} else {
		b.WriteString(strings.TrimSpace(draft))
		b.WriteString("\n")
	}
	b.WriteString("\nOptional reference. Use it only if the draft points at it:\n")
	b.WriteString("Title: ")
	if strings.TrimSpace(title) == "" {
		b.WriteString("(none)\n")
	} else {
		b.WriteString(strings.TrimSpace(title))
		b.WriteString("\n")
	}
	b.WriteString("Article:\n")
	if strings.TrimSpace(article) == "" {
		b.WriteString("(none)\n")
	} else {
		b.WriteString(clip(strings.TrimSpace(article), 2500))
		b.WriteString("\n")
	}
	b.WriteString("\nReturn a light edit of the draft. Do not invent a new task from the article.")
	return b.String()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
