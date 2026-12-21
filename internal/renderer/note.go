package renderer

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

type waitingNote struct {
	What     string        `json:"what"`
	Mermaid  string        `json:"mermaid"`
	Why      []string      `json:"why"`
	Warnings []noteWarning `json:"warnings"`
}

type noteWarning struct {
	Title string `json:"title"`
	Risk  string `json:"risk"`
	Safe  string `json:"safe"`
}

func NoteFragment(raw string) (string, error) {
	note, err := parseWaitingNote(raw)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(note.What) == "" {
		return "", fmt.Errorf("waiting note missing what")
	}
	return noteHTML(note), nil
}

func parseWaitingNote(raw string) (waitingNote, error) {
	text := strings.TrimSpace(raw)
	text = stripFence(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return waitingNote{}, fmt.Errorf("waiting note is not JSON")
	}
	var note waitingNote
	if err := json.Unmarshal([]byte(text[start:end+1]), &note); err != nil {
		return waitingNote{}, fmt.Errorf("decode waiting note: %w", err)
	}
	return note, nil
}

func noteHTML(note waitingNote) string {
	var b strings.Builder
	b.WriteString("<h2>在做什麼</h2>\n")
	for _, line := range noteLines(note.What) {
		b.WriteString("<p>")
		b.WriteString(html.EscapeString(line))
		b.WriteString("</p>\n")
	}

	if mermaid := strings.TrimSpace(note.Mermaid); mermaid != "" {
		b.WriteString("<h2>怎麼走</h2>\n<pre class=\"mermaid\">")
		b.WriteString(html.EscapeString(cleanMermaidSource(mermaid)))
		b.WriteString("</pre>\n")
	}

	why := compactLines(note.Why, 3)
	if len(why) > 0 {
		b.WriteString("<h2>解釋</h2>\n")
		for _, line := range why {
			b.WriteString("<p>")
			b.WriteString(html.EscapeString(line))
			b.WriteString("</p>\n")
		}
	}

	warnings := note.Warnings
	if len(warnings) > 3 {
		warnings = warnings[:3]
	}
	var cards []noteWarning
	for _, card := range warnings {
		if strings.TrimSpace(card.Title) == "" && strings.TrimSpace(card.Risk) == "" && strings.TrimSpace(card.Safe) == "" {
			continue
		}
		cards = append(cards, card)
	}
	if len(cards) > 0 {
		b.WriteString("<h2>注意</h2>\n<ul class=\"watch-list\">\n")
		for _, card := range cards {
			b.WriteString("<li><strong>")
			b.WriteString(html.EscapeString(strings.TrimSpace(card.Title)))
			b.WriteString("</strong><p>")
			b.WriteString(html.EscapeString(strings.TrimSpace(card.Risk)))
			b.WriteString("</p><p>")
			b.WriteString(html.EscapeString(strings.TrimSpace(card.Safe)))
			b.WriteString("</p></li>\n")
		}
		b.WriteString("</ul>\n")
	}
	return b.String()
}

func noteLines(text string) []string {
	lines := compactLines(strings.Split(text, "\n"), 2)
	if len(lines) == 0 {
		return []string{strings.TrimSpace(text)}
	}
	return lines
}

func compactLines(lines []string, limit int) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out
}
