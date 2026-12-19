package prompts

import (
	"fmt"
	"strings"
)

const systemPrompt = `You write a tiny waiting note for a software engineer. This is not a design doc.

Write in Traditional Chinese (繁體中文). Keep it casual, like talking to a teammate. No formal 書面語. Avoid words like 本篇、應、須、進行、予以.

Keep code identifiers, file names, APIs, and HTML tags unchanged.

Return ONLY an HTML fragment. No markdown fences, no commentary, no <html>, no <head>, no <body>, no <style>, and no <script>.

Allowed tags: h2, p, ul, ol, li, code, strong, br.

Use exactly this shape:
<h2>在做什麼</h2>
<p>一句話講完。</p>
<h2>怎麼走</h2>
<ol>
<li>短步驟</li>
</ol>
<h2>注意</h2>
<ul>
<li>最多三點</li>
</ul>

Hard limits:
- 怎麼走: 3 to 5 steps
- 注意: 0 to 3 items; omit the whole 注意 section if there is nothing useful
- Each line is one short sentence, about 20 Chinese characters if you can
- No long paragraphs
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
	b.WriteString("\n\n用輕鬆的繁體中文，寫成很短的筆記。只回傳 HTML fragment。")
	return b.String()
}

func RetryUser(title, summary, files, previous string) string {
	return fmt.Sprintf("%s\n\nThe previous reply was not a usable HTML fragment:\n%s\n\nReturn only a short Traditional Chinese HTML fragment this time.", User(title, summary, files), clip(previous, 400))
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
