package renderer

import "strings"

const promptPanelHTML = `<aside class="prompt-panel">
      <header class="prompt-head">
        <h2>Revise</h2>
        <p>This article has its own revise session.</p>
      </header>
      <div id="prompt-chat" class="prompt-chat"></div>
      <textarea id="next-prompt" rows="10" placeholder="Write a draft. Revise sends it to the secondary LLM."></textarea>
      <div class="prompt-actions">
        <span id="prompt-status" class="muted"></span>
        <button type="button" id="prompt-copy" class="secondary outline">Copy</button>
        <button type="button" id="prompt-bad" class="secondary outline">Bad</button>
        <button type="button" id="prompt-revise">Revise</button>
      </div>
    </aside>`

const promptPanelScript = `<script>
    function nextPromptURL() {
      const parts = location.pathname.split("/").filter(Boolean);
      if (parts[0] === "w" && parts[1]) return "/w/" + parts[1] + "/next-prompt";
      return "/next-prompt";
    }
    function nextPromptLoadURL() {
      const id = articleID();
      return id ? nextPromptURL() + "?article_id=" + encodeURIComponent(id) : nextPromptURL();
    }
    function articleID() {
      const parts = location.pathname.split("/").filter(Boolean);
      return (parts[parts.length - 1] || "").replace(/\.html$/, "");
    }
    function setPromptStatus(text) {
      const mount = document.getElementById("prompt-status");
      if (mount) mount.textContent = text || "";
    }
    function articleContext() {
      const title = document.querySelector(".page-head h1");
      const article = document.querySelector("article.explain");
      return {
        title: title ? title.textContent.trim() : "",
        article: article ? article.innerText.trim() : "",
        article_id: articleID()
      };
    }
    function badRevisePrompt() {
      const box = document.getElementById("next-prompt");
      const current = box ? box.value : "";
      const lastYou = document.querySelector("#prompt-chat .prompt-turn:last-of-type .prompt-msg.you p");
      const lastModel = document.querySelector("#prompt-chat .prompt-turn:last-of-type .prompt-msg.model p");
      if (lastYou && lastModel && current.trim() === (lastModel.textContent || "").trim()) {
        return lastYou.textContent || current;
      }
      return current;
    }
    function renderPromptChat(chat) {
      const mount = document.getElementById("prompt-chat");
      if (!mount) return;
      mount.replaceChildren();
      (chat || []).forEach(function (turn) {
        const wrap = document.createElement("div");
        wrap.className = "prompt-turn";
        wrap.append(promptBubble("You", turn.original || ""), promptBubble("Secondary", turn.revised || ""));
        mount.append(wrap);
      });
      const last = mount.lastElementChild;
      if (last) last.scrollIntoView({ block: "nearest" });
    }
    function promptBubble(label, text) {
      const item = document.createElement("article");
      item.className = "prompt-msg " + (label === "You" ? "you" : "model");
      const strong = document.createElement("strong");
      strong.textContent = label;
      const p = document.createElement("p");
      p.textContent = text;
      item.append(strong, p);
      return item;
    }
    async function loadNextPrompt() {
      const box = document.getElementById("next-prompt");
      if (!box) return;
      try {
        const res = await fetch(nextPromptLoadURL(), { cache: "no-store" });
        if (!res.ok) return;
        const data = await res.json();
        box.value = data.prompt || "";
        renderPromptChat(data.chat || []);
      } catch (_) {}
    }
    async function saveNextPrompt() {
      const box = document.getElementById("next-prompt");
      if (!box) return;
      setPromptStatus("Saving…");
      try {
        const res = await fetch(nextPromptURL(), {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ prompt: box.value, article_id: articleID() })
        });
        setPromptStatus(res.ok ? "Saved" : "Could not save");
      } catch (_) {
        setPromptStatus("Could not save");
      }
    }
    async function reviseNextPrompt(bad) {
      const box = document.getElementById("next-prompt");
      const reviseButton = document.getElementById("prompt-revise");
      const badButton = document.getElementById("prompt-bad");
      if (!box) return;
      const original = bad ? badRevisePrompt() : box.value;
      setPromptStatus(bad ? "Revising without article…" : "Revising…");
      if (reviseButton) reviseButton.disabled = true;
      if (badButton) badButton.disabled = true;
      try {
        const ctx = articleContext();
        const res = await fetch(nextPromptURL() + "/revise", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            prompt: original,
            title: bad ? "" : ctx.title,
            article: bad ? "" : ctx.article,
            article_id: ctx.article_id,
            bad: !!bad
          })
        });
        if (!res.ok) {
          setPromptStatus("Could not revise");
          return;
        }
        const data = await res.json();
        const revised = data.revised || data.prompt || original;
        renderPromptChat(data.chat || [{ original: data.original || original, revised: revised }]);
        box.value = revised;
        setPromptStatus("Revised");
      } catch (_) {
        setPromptStatus("Could not revise");
      } finally {
        if (reviseButton) reviseButton.disabled = false;
        if (badButton) badButton.disabled = false;
      }
    }
    async function copyNextPrompt() {
      const box = document.getElementById("next-prompt");
      const last = document.querySelector("#prompt-chat .prompt-msg.model:last-of-type p");
      const text = (box && box.value.trim()) ? box.value : (last ? last.textContent : "");
      try {
        await navigator.clipboard.writeText(text);
        setPromptStatus("Copied");
      } catch (_) {
        if (box) box.select();
        setPromptStatus("Select and copy");
      }
    }
    const promptBox = document.getElementById("next-prompt");
    const promptCopy = document.getElementById("prompt-copy");
    const promptBad = document.getElementById("prompt-bad");
    const promptRevise = document.getElementById("prompt-revise");
    if (promptCopy) promptCopy.addEventListener("click", copyNextPrompt);
    if (promptBad) promptBad.addEventListener("click", function () { reviseNextPrompt(true); });
    if (promptRevise) promptRevise.addEventListener("click", function () { reviseNextPrompt(false); });
    if (promptBox) {
      let timer = 0;
      promptBox.addEventListener("input", function () {
        setPromptStatus("Unsaved");
        clearTimeout(timer);
        timer = setTimeout(saveNextPrompt, 600);
      });
    }
    loadNextPrompt();
  </script>`

func EnsurePromptPanel(page string) string {
	if !strings.Contains(page, `id="next-prompt"`) {
		page = addArticlePageClass(page)
		page = wrapArticleLayout(page)
	} else {
		page = refreshPromptPanel(page)
	}
	page = refreshPromptScript(page)
	return page
}

func addArticlePageClass(page string) string {
	if strings.Contains(page, `class="container article-page"`) {
		return page
	}
	return strings.Replace(page, `<main class="container">`, `<main class="container article-page">`, 1)
}

func wrapArticleLayout(page string) string {
	if strings.Contains(page, `class="article-layout"`) {
		if !strings.Contains(page, `id="next-prompt"`) {
			return strings.Replace(page, "</main>", promptPanelHTML+"\n  </main>", 1)
		}
		return page
	}
	start := strings.Index(page, `<header class="page-head">`)
	if start < 0 {
		start = strings.Index(page, `<article class="explain">`)
	}
	mainEnd := strings.Index(page, "</main>")
	if start < 0 || mainEnd < 0 || start > mainEnd {
		return page
	}
	end := strings.LastIndex(page[:mainEnd], "</article>")
	if end < 0 || end < start {
		return page
	}
	end += len("</article>")
	var b strings.Builder
	b.WriteString(page[:start])
	b.WriteString(`<div class="article-layout">` + "\n    <div class=\"article-main\">\n    ")
	b.WriteString(page[start:end])
	b.WriteString("\n    </div>\n    ")
	b.WriteString(promptPanelHTML)
	b.WriteString("\n  </div>")
	b.WriteString(page[end:])
	return b.String()
}

func refreshPromptPanel(page string) string {
	start := strings.Index(page, `<aside class="prompt-panel">`)
	if start < 0 {
		return page
	}
	end := strings.Index(page[start:], "</aside>")
	if end < 0 {
		return page
	}
	end += start + len("</aside>")
	return page[:start] + promptPanelHTML + page[end:]
}

func refreshPromptScript(page string) string {
	for {
		start := strings.Index(page, "<script>")
		if start < 0 {
			break
		}
		relEnd := strings.Index(page[start:], "</script>")
		if relEnd < 0 {
			break
		}
		end := start + relEnd + len("</script>")
		if strings.Contains(page[start:end], "loadNextPrompt") {
			page = page[:start] + page[end:]
			continue
		}
		next := strings.Index(page[end:], "<script>")
		if next < 0 {
			break
		}
		prefix := page[:end]
		return prefix + refreshPromptScript(page[end:])
	}
	return strings.Replace(page, "</body>", promptPanelScript+"\n</body>", 1)
}
