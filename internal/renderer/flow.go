package renderer

import (
	"fmt"
	"html"
	"strings"
)

const mermaidSnippet = `<script src="/mermaid.min.js"></script>
<script>
  function renderFlows() {
    if (!window.mermaid || !document.querySelector(".mermaid")) return;
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme: "neutral",
      fontFamily: '"Segoe UI", "PingFang TC", "Helvetica Neue", sans-serif',
      flowchart: { htmlLabels: false, curve: "linear", padding: 10, nodeSpacing: 28, rankSpacing: 30 }
    });
    mermaid.run({ querySelector: ".mermaid" });
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", renderFlows);
  else renderFlows();
</script>`

func PrepareArticle(page []byte) []byte {
	htmlPage := GraphifyWalkthrough(string(page))
	htmlPage = WatchifyNotes(htmlPage)
	htmlPage = string(InjectArticleStatus([]byte(htmlPage)))
	htmlPage = EnsurePromptPanel(htmlPage)
	htmlPage = EnsureMermaid(htmlPage)
	return []byte(htmlPage)
}

func GraphifyWalkthrough(page string) string {
	page = cleanMermaidBlocks(page)
	const heading = "<h2>怎麼走</h2>"
	start := strings.Index(page, heading)
	if start < 0 {
		return page
	}
	rest := page[start+len(heading):]
	trimmed := strings.TrimLeft(rest, " \t\r\n")
	offset := len(rest) - len(trimmed)
	if strings.HasPrefix(trimmed, `<pre class="mermaid">`) || strings.HasPrefix(trimmed, `<div class="mermaid">`) {
		return page
	}
	if !strings.HasPrefix(trimmed, "<ol>") && !strings.HasPrefix(trimmed, "<ul>") {
		return page
	}
	closeTag := "</ol>"
	if strings.HasPrefix(trimmed, "<ul>") {
		closeTag = "</ul>"
	}
	endRel := strings.Index(trimmed, closeTag)
	if endRel < 0 {
		return page
	}
	steps := extractListItems(trimmed[:endRel+len(closeTag)])
	if len(steps) == 0 {
		return page
	}
	graph := `<pre class="mermaid">` + html.EscapeString(stepsToMermaid(steps)) + `</pre>`
	absStart := start + len(heading) + offset
	absEnd := absStart + endRel + len(closeTag)
	return page[:absStart] + "\n" + graph + page[absEnd:]
}

func EnsureMermaid(page string) string {
	if !strings.Contains(page, `class="mermaid"`) || strings.Contains(page, `/mermaid.min.js`) {
		return page
	}
	return strings.Replace(page, "</body>", mermaidSnippet+"\n</body>", 1)
}

func extractListItems(list string) []string {
	var steps []string
	rest := list
	for {
		start := strings.Index(rest, "<li>")
		if start < 0 {
			return steps
		}
		rest = rest[start+4:]
		end := strings.Index(rest, "</li>")
		if end < 0 {
			return steps
		}
		text := strings.TrimSpace(stripTags(rest[:end]))
		if text != "" {
			steps = append(steps, text)
		}
		rest = rest[end+5:]
	}
}

func stepsToMermaid(steps []string) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for i, step := range steps {
		fmt.Fprintf(&b, "  s%d[\"%s\"]\n", i+1, mermaidLabel(step))
	}
	for i := 1; i < len(steps); i++ {
		fmt.Fprintf(&b, "  s%d --> s%d\n", i, i+1)
	}
	return strings.TrimSpace(b.String())
}

func mermaidLabel(step string) string {
	step = strings.Join(strings.Fields(step), " ")
	step = strings.ReplaceAll(step, `"`, "'")
	step = strings.ReplaceAll(step, "]", "］")
	step = strings.ReplaceAll(step, "[", "［")
	return step
}

func cleanMermaidBlocks(page string) string {
	const open = `<pre class="mermaid">`
	var b strings.Builder
	rest := page
	for {
		start := strings.Index(rest, open)
		if start < 0 {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:start+len(open)])
		rest = rest[start+len(open):]
		end := strings.Index(rest, "</pre>")
		if end < 0 {
			b.WriteString(rest)
			return b.String()
		}
		src := html.UnescapeString(rest[:end])
		b.WriteString(html.EscapeString(cleanMermaidSource(src)))
		b.WriteString("</pre>")
		rest = rest[end+len("</pre>"):]
	}
}

func cleanMermaidSource(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		low := strings.ToLower(line)
		if strings.Contains(low, "click ") || strings.Contains(low, "javascript") || strings.Contains(low, "<") || strings.Contains(low, "classdef") || strings.Contains(low, "linkstyle") || strings.Contains(low, "style ") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}
