package renderer

import (
	"fmt"
	"html"
	"html/template"
	"strings"
	"unicode"
)

var allowedTags = map[string]bool{
	"h2": true, "h3": true, "h4": true,
	"p": true, "ul": true, "ol": true, "li": true,
	"pre": true, "code": true, "strong": true, "em": true, "b": true, "i": true,
	"blockquote": true, "table": true, "thead": true, "tbody": true,
	"tr": true, "th": true, "td": true,
	"details": true, "summary": true,
	"br": true, "hr": true,
	"span": true, "div": true,
}

var voidTags = map[string]bool{"br": true, "hr": true}

func SanitizeFragment(raw string) (template.HTML, error) {
	fragment := NormalizeFragment(raw)
	if strings.TrimSpace(fragment) == "" {
		return "", fmt.Errorf("empty explanation fragment")
	}
	if !looksLikeHTML(fragment) {
		fragment = markdownishToHTML(fragment)
	}

	cleaned := sanitizeHTML(fragment)
	cleaned = GraphifyWalkthrough(cleaned)
	cleaned = WatchifyNotes(cleaned)
	if strings.TrimSpace(stripTags(cleaned)) == "" {
		return "", fmt.Errorf("explanation fragment had no readable text")
	}
	return template.HTML(cleaned), nil
}

func NormalizeFragment(raw string) string {
	text := strings.TrimSpace(raw)
	text = stripFence(text)
	if body := extractBody(text); body != "" {
		text = body
	}
	return strings.TrimSpace(text)
}

func stripFence(text string) string {
	if !strings.HasPrefix(text, "```") {
		return text
	}
	text = strings.TrimPrefix(text, "```")
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}
	if i := strings.LastIndex(text, "```"); i >= 0 {
		text = text[:i]
	}
	return strings.TrimSpace(text)
}

func extractBody(text string) string {
	lower := strings.ToLower(text)
	start := strings.Index(lower, "<body")
	if start < 0 {
		return ""
	}
	gt := strings.Index(text[start:], ">")
	if gt < 0 {
		return ""
	}
	content := text[start+gt+1:]
	end := strings.LastIndex(strings.ToLower(content), "</body>")
	if end >= 0 {
		content = content[:end]
	}
	return strings.TrimSpace(content)
}

func looksLikeHTML(text string) bool {
	return strings.Contains(text, "<") && strings.Contains(text, ">")
}

func markdownishToHTML(text string) string {
	blocks := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	var b strings.Builder
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		b.WriteString("<p>")
		b.WriteString(html.EscapeString(block))
		b.WriteString("</p>")
	}
	return b.String()
}

func sanitizeHTML(fragment string) string {
	var b strings.Builder
	skip := 0
	i := 0
	for i < len(fragment) {
		if fragment[i] != '<' {
			start := i
			for i < len(fragment) && fragment[i] != '<' {
				i++
			}
			if skip == 0 {
				b.WriteString(html.EscapeString(html.UnescapeString(fragment[start:i])))
			}
			continue
		}
		if strings.HasPrefix(fragment[i:], "<!--") {
			endComment := strings.Index(fragment[i+4:], "-->")
			if endComment < 0 {
				break
			}
			i += 4 + endComment + 3
			continue
		}
		end := strings.IndexByte(fragment[i:], '>')
		if end < 0 {
			if skip == 0 {
				b.WriteString(html.EscapeString(fragment[i:]))
			}
			break
		}
		raw := fragment[i : i+end+1]
		i += end + 1
		tag, closing, selfClosing, attrs := parseTag(raw)
		if tag == "" {
			continue
		}
		if skip > 0 {
			if closing {
				skip--
			} else if !selfClosing && !voidTags[tag] {
				skip++
			}
			continue
		}
		if !allowedTags[tag] {
			if !closing && !selfClosing && !voidTags[tag] {
				skip++
			}
			continue
		}
		if closing {
			if !voidTags[tag] {
				b.WriteString("</")
				b.WriteString(tag)
				b.WriteByte('>')
			}
			continue
		}
		b.WriteByte('<')
		b.WriteString(tag)
		b.WriteString(safeAttrs(tag, attrs))
		if selfClosing || voidTags[tag] {
			b.WriteByte('>')
		} else {
			b.WriteByte('>')
		}
	}
	return b.String()
}

func parseTag(raw string) (tag string, closing, selfClosing bool, attrs string) {
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(raw, "<"), ">"))
	if inner == "" || strings.HasPrefix(inner, "!") || strings.HasPrefix(inner, "?") {
		return "", false, false, ""
	}
	if strings.HasPrefix(inner, "/") {
		closing = true
		inner = strings.TrimSpace(inner[1:])
	}
	if strings.HasSuffix(inner, "/") {
		selfClosing = true
		inner = strings.TrimSpace(strings.TrimSuffix(inner, "/"))
	}
	name, rest, _ := strings.Cut(inner, " ")
	name = strings.ToLower(strings.TrimSpace(name))
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return "", false, false, ""
		}
	}
	return name, closing, selfClosing, strings.TrimSpace(rest)
}

func safeAttrs(tag, attrs string) string {
	if attrs == "" {
		return ""
	}
	var b strings.Builder
	for _, part := range splitAttrs(attrs) {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(key))
		value := strings.Trim(strings.TrimSpace(val), `"'`)
		switch name {
		case "class", "id":
			if safeToken(value) {
				b.WriteByte(' ')
				b.WriteString(name)
				b.WriteString(`="`)
				b.WriteString(html.EscapeString(value))
				b.WriteByte('"')
			}
		case "colspan", "rowspan":
			if (tag == "td" || tag == "th") && safeNumber(value) {
				b.WriteByte(' ')
				b.WriteString(name)
				b.WriteString(`="`)
				b.WriteString(value)
				b.WriteByte('"')
			}
		}
	}
	return b.String()
}

func splitAttrs(attrs string) []string {
	var parts []string
	var cur strings.Builder
	quote := rune(0)
	for _, r := range attrs {
		switch {
		case quote != 0:
			cur.WriteRune(r)
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
			cur.WriteRune(r)
		case unicode.IsSpace(r):
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func safeToken(s string) bool {
	if s == "" || len(s) > 80 {
		return false
	}
	for _, r := range s {
		if r == ' ' || r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return false
	}
	return true
}

func safeNumber(s string) bool {
	if s == "" || len(s) > 3 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return html.UnescapeString(b.String())
}
