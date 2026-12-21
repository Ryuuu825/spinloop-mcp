package renderer

import (
	"html"
	"strings"
)

type watchCard struct {
	Title string
	Bad   string
	Good  string
	Text  string
}

func WatchifyNotes(page string) string {
	const heading = "<h2>注意</h2>"
	start := strings.Index(page, heading)
	if start < 0 {
		return page
	}
	rest := page[start+len(heading):]
	trimmed := strings.TrimLeft(rest, " \t\r\n")
	offset := len(rest) - len(trimmed)
	if !strings.HasPrefix(trimmed, "<ul") {
		return page
	}
	endRel := strings.Index(trimmed, "</ul>")
	if endRel < 0 {
		return page
	}
	cards := extractWatchCards(trimmed[:endRel+len("</ul>")])
	if len(cards) == 0 {
		return page
	}
	absStart := start + len(heading) + offset
	absEnd := absStart + endRel + len("</ul>")
	return page[:absStart] + "\n" + renderWatchList(cards) + page[absEnd:]
}

func extractWatchCards(list string) []watchCard {
	var cards []watchCard
	rest := list
	for {
		start := strings.Index(rest, "<li")
		if start < 0 {
			return cards
		}
		gt := strings.Index(rest[start:], ">")
		if gt < 0 {
			return cards
		}
		rest = rest[start+gt+1:]
		end := strings.Index(rest, "</li>")
		if end < 0 {
			return cards
		}
		card := parseWatchCard(rest[:end])
		if card.Title != "" || card.Bad != "" || card.Good != "" || card.Text != "" {
			cards = append(cards, card)
		}
		rest = rest[end+5:]
	}
}

func parseWatchCard(inner string) watchCard {
	card := watchCard{
		Title: strings.TrimSpace(stripTags(firstTagContent(inner, "strong"))),
	}
	paragraphs := tagContents(inner, "p")
	if len(paragraphs) > 0 {
		card.Bad = strings.TrimSpace(stripTags(paragraphs[0]))
	}
	if len(paragraphs) > 1 {
		card.Good = strings.TrimSpace(stripTags(paragraphs[1]))
	}
	if card.Bad == "" && card.Good == "" {
		rest := inner
		if card.Title != "" {
			rest = stripFirstTag(inner, "strong")
		}
		card.Text = strings.TrimSpace(stripTags(rest))
		card.Text = strings.TrimLeft(card.Text, "：: \t")
	}
	return card
}

func stripFirstTag(fragment, tag string) string {
	open := "<" + tag
	close := "</" + tag + ">"
	start := strings.Index(fragment, open)
	if start < 0 {
		return fragment
	}
	gt := strings.Index(fragment[start:], ">")
	if gt < 0 {
		return fragment
	}
	rest := fragment[start+gt+1:]
	end := strings.Index(rest, close)
	if end < 0 {
		return fragment
	}
	return fragment[:start] + rest[end+len(close):]
}

func renderWatchList(cards []watchCard) string {
	var b strings.Builder
	b.WriteString(`<ul class="watch-list">`)
	for _, card := range cards {
		b.WriteString(`<li class="watch-card">`)
		if card.Title != "" {
			b.WriteString("<strong>")
			b.WriteString(html.EscapeString(card.Title))
			b.WriteString("</strong>")
		}
		if card.Bad != "" {
			b.WriteString(`<p class="watch-bad">`)
			b.WriteString(html.EscapeString(card.Bad))
			b.WriteString("</p>")
		}
		if card.Good != "" {
			b.WriteString(`<p class="watch-good">`)
			b.WriteString(html.EscapeString(card.Good))
			b.WriteString("</p>")
		}
		if card.Text != "" {
			b.WriteString("<p>")
			b.WriteString(html.EscapeString(card.Text))
			b.WriteString("</p>")
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul>")
	return b.String()
}

func firstTagContent(fragment, tag string) string {
	items := tagContents(fragment, tag)
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

func tagContents(fragment, tag string) []string {
	var out []string
	open := "<" + tag
	close := "</" + tag + ">"
	rest := fragment
	for {
		start := strings.Index(rest, open)
		if start < 0 {
			return out
		}
		gt := strings.Index(rest[start:], ">")
		if gt < 0 {
			return out
		}
		rest = rest[start+gt+1:]
		end := strings.Index(rest, close)
		if end < 0 {
			return out
		}
		out = append(out, rest[:end])
		rest = rest[end+len(close):]
	}
}
