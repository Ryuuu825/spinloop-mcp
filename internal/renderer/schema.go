package renderer

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

const (
	StyleAuto         = "auto"
	StyleTrafficLight = "traffic_light"
	StyleConveyor     = "conveyor"
	StyleBeforeAfter  = "before_after"
	StyleStatePanel   = "state_panel"
	StyleFlipCards    = "flip_cards"
)

var Styles = []string{
	StyleTrafficLight,
	StyleConveyor,
	StyleBeforeAfter,
	StyleStatePanel,
	StyleFlipCards,
}

type Step struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type TrafficLight struct {
	Title       string `json:"title"`
	HappyPath   []Step `json:"happy_path"`
	BreakPath   []Step `json:"break_path"`
	SuccessLine string `json:"success_line"`
	FailLine    string `json:"fail_line"`
}

type Conveyor struct {
	Title       string `json:"title"`
	PacketLabel string `json:"packet_label"`
	Stations    []Step `json:"stations"`
}

type Field struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Changed bool   `json:"changed"`
}

type BeforeAfter struct {
	Title  string  `json:"title"`
	Before []Field `json:"before"`
	After  []Field `json:"after"`
}

type Action struct {
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
	Note  string `json:"note"`
}

type StatePanel struct {
	Title   string   `json:"title"`
	States  []string `json:"states"`
	Initial string   `json:"initial"`
	Actions []Action `json:"actions"`
}

type Card struct {
	Heading string   `json:"heading"`
	Points  []string `json:"points"`
}

type FlipCards struct {
	Title string `json:"title"`
	Cards []Card `json:"cards"`
}

func ValidStyle(style string) bool {
	if style == StyleAuto {
		return true
	}
	for _, s := range Styles {
		if s == style {
			return true
		}
	}
	return false
}

func Schema(style string) (string, map[string]any) {
	switch style {
	case StyleTrafficLight:
		return "traffic_light", objectSchema(map[string]any{
			"title":        stringSchema(),
			"happy_path":   stepsSchema(3, 4),
			"break_path":   stepsSchema(3, 4),
			"success_line": stringSchema(),
			"fail_line":    stringSchema(),
		}, []string{"title", "happy_path", "break_path", "success_line", "fail_line"})
	case StyleConveyor:
		return "conveyor", objectSchema(map[string]any{
			"title":        stringSchema(),
			"packet_label": stringSchema(),
			"stations":     stepsSchema(3, 4),
		}, []string{"title", "packet_label", "stations"})
	case StyleBeforeAfter:
		return "before_after", objectSchema(map[string]any{
			"title":  stringSchema(),
			"before": fieldsSchema(false, 2, 6),
			"after":  fieldsSchema(true, 2, 6),
		}, []string{"title", "before", "after"})
	case StyleStatePanel:
		return "state_panel", objectSchema(map[string]any{
			"title":   stringSchema(),
			"states":  map[string]any{"type": "array", "minItems": 2, "maxItems": 4, "items": stringSchema()},
			"initial": stringSchema(),
			"actions": map[string]any{
				"type":     "array",
				"minItems": 2,
				"maxItems": 3,
				"items": objectSchema(map[string]any{
					"label": stringSchema(),
					"from":  stringSchema(),
					"to":    stringSchema(),
					"note":  stringSchema(),
				}, []string{"label", "from", "to", "note"}),
			},
		}, []string{"title", "states", "initial", "actions"})
	case StyleFlipCards:
		return "flip_cards", objectSchema(map[string]any{
			"title": stringSchema(),
			"cards": map[string]any{
				"type":     "array",
				"minItems": 3,
				"maxItems": 3,
				"items": objectSchema(map[string]any{
					"heading": stringSchema(),
					"points":  map[string]any{"type": "array", "minItems": 1, "maxItems": 2, "items": stringSchema()},
				}, []string{"heading", "points"}),
			},
		}, []string{"title", "cards"})
	default:
		return "toy", objectSchema(map[string]any{"title": stringSchema()}, []string{"title"})
	}
}

func Parse(style, raw, fallbackTitle string) (any, string, error) {
	raw = ExtractJSON(raw)
	raw = rewriteAliases(style, raw)
	switch style {
	case StyleTrafficLight:
		var data TrafficLight
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil, "", err
		}
		if err := normalizeTraffic(&data, fallbackTitle); err != nil {
			return nil, "", err
		}
		return data, data.Title, nil
	case StyleConveyor:
		var data Conveyor
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil, "", err
		}
		if err := normalizeConveyor(&data, fallbackTitle); err != nil {
			return nil, "", err
		}
		return data, data.Title, nil
	case StyleBeforeAfter:
		var data BeforeAfter
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil, "", err
		}
		if err := normalizeBeforeAfter(&data, fallbackTitle); err != nil {
			return nil, "", err
		}
		return data, data.Title, nil
	case StyleStatePanel:
		var data StatePanel
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil, "", err
		}
		if err := normalizeStatePanel(&data, fallbackTitle); err != nil {
			return nil, "", err
		}
		return data, data.Title, nil
	case StyleFlipCards:
		var data FlipCards
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil, "", err
		}
		if err := normalizeFlipCards(&data, fallbackTitle); err != nil {
			return nil, "", err
		}
		return data, data.Title, nil
	default:
		return nil, "", fmt.Errorf("unknown style %q", style)
	}
}

func ExtractJSON(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}

func normalizeTraffic(data *TrafficLight, fallbackTitle string) error {
	data.Title = titleOr(data.Title, fallbackTitle)
	data.HappyPath = clipSteps(data.HappyPath, 3, 4)
	data.BreakPath = clipSteps(data.BreakPath, 3, 4)
	data.SuccessLine = clipText(data.SuccessLine, 80)
	data.FailLine = clipText(data.FailLine, 80)
	if len(data.HappyPath) < 3 || len(data.BreakPath) < 3 {
		return fmt.Errorf("traffic_light needs 3-4 steps on both paths")
	}
	if data.SuccessLine == "" || data.FailLine == "" {
		return fmt.Errorf("traffic_light missing result lines")
	}
	return nil
}

func normalizeConveyor(data *Conveyor, fallbackTitle string) error {
	data.Title = titleOr(data.Title, fallbackTitle)
	data.PacketLabel = clipText(data.PacketLabel, 24)
	if data.PacketLabel == "" {
		data.PacketLabel = "packet"
	}
	data.Stations = clipSteps(data.Stations, 3, 4)
	if len(data.Stations) < 3 {
		return fmt.Errorf("conveyor needs 3-4 stations")
	}
	return nil
}

func normalizeBeforeAfter(data *BeforeAfter, fallbackTitle string) error {
	data.Title = titleOr(data.Title, fallbackTitle)
	data.Before = clipFields(data.Before, 6)
	data.After = clipFields(data.After, 6)
	if len(data.Before) < 2 || len(data.After) < 2 {
		return fmt.Errorf("before_after needs at least 2 fields on each side")
	}
	return nil
}

func normalizeStatePanel(data *StatePanel, fallbackTitle string) error {
	data.Title = titleOr(data.Title, fallbackTitle)
	states := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, state := range data.States {
		state = clipText(state, 18)
		if state == "" || seen[strings.ToLower(state)] {
			continue
		}
		seen[strings.ToLower(state)] = true
		states = append(states, state)
		if len(states) == 4 {
			break
		}
	}
	if len(states) < 2 {
		return fmt.Errorf("state_panel needs at least 2 states")
	}
	data.States = states
	data.Initial = clipText(data.Initial, 18)
	if !containsFold(states, data.Initial) {
		data.Initial = states[0]
	}
	actions := make([]Action, 0, 3)
	for _, action := range data.Actions {
		action.Label = clipText(action.Label, 24)
		action.From = clipText(action.From, 18)
		action.To = clipText(action.To, 18)
		action.Note = clipText(action.Note, 80)
		if action.Label == "" || !containsFold(states, action.From) || !containsFold(states, action.To) {
			continue
		}
		actions = append(actions, action)
		if len(actions) == 3 {
			break
		}
	}
	if len(actions) < 2 {
		return fmt.Errorf("state_panel needs 2-3 valid actions")
	}
	data.Actions = actions
	return nil
}

func normalizeFlipCards(data *FlipCards, fallbackTitle string) error {
	data.Title = titleOr(data.Title, fallbackTitle)
	wanted := []string{"What Changed", "Hidden Assumptions", "Where to Check First"}
	cards := make([]Card, 0, 3)
	for i, heading := range wanted {
		card := Card{Heading: heading}
		if i < len(data.Cards) {
			points := make([]string, 0, 2)
			for _, point := range data.Cards[i].Points {
				point = clipText(point, 60)
				if point == "" {
					continue
				}
				points = append(points, point)
				if len(points) == 2 {
					break
				}
			}
			card.Points = points
		}
		if len(card.Points) == 0 {
			return fmt.Errorf("flip_cards card %q has no points", heading)
		}
		cards = append(cards, card)
	}
	data.Cards = cards
	return nil
}

func clipSteps(steps []Step, min, max int) []Step {
	out := make([]Step, 0, max)
	for _, step := range steps {
		step.Label = clipText(step.Label, 32)
		step.Detail = clipText(step.Detail, 72)
		if step.Label == "" {
			continue
		}
		if step.Detail == "" {
			step.Detail = step.Label
		}
		out = append(out, step)
		if len(out) == max {
			break
		}
	}
	if len(out) < min {
		return out
	}
	return out
}

func clipFields(fields []Field, max int) []Field {
	out := make([]Field, 0, max)
	for _, field := range fields {
		field.Key = clipText(field.Key, 24)
		field.Value = clipText(field.Value, 48)
		if field.Key == "" {
			continue
		}
		out = append(out, field)
		if len(out) == max {
			break
		}
	}
	return out
}

func titleOr(title, fallback string) string {
	title = clipText(title, 48)
	if title != "" {
		return title
	}
	return clipText(fallback, 48)
}

func clipText(s string, max int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if max <= 0 || len([]rune(s)) <= max {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

func containsFold(items []string, want string) bool {
	for _, item := range items {
		if strings.EqualFold(item, want) {
			return true
		}
	}
	return false
}

func Slug(title string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "toy"
	}
	return slug
}

func objectSchema(props map[string]any, required []string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	}
}

func stringSchema() map[string]any {
	return map[string]any{"type": "string"}
}

func stepsSchema(minItems, maxItems int) map[string]any {
	return map[string]any{
		"type":     "array",
		"minItems": minItems,
		"maxItems": maxItems,
		"items": objectSchema(map[string]any{
			"label":  stringSchema(),
			"detail": stringSchema(),
		}, []string{"label", "detail"}),
	}
}

func fieldsSchema(withChanged bool, minItems, maxItems int) map[string]any {
	props := map[string]any{
		"key":   stringSchema(),
		"value": stringSchema(),
	}
	required := []string{"key", "value"}
	if withChanged {
		props["changed"] = map[string]any{"type": "boolean"}
		required = append(required, "changed")
	}
	return map[string]any{
		"type":     "array",
		"minItems": minItems,
		"maxItems": maxItems,
		"items":    objectSchema(props, required),
	}
}

func rewriteAliases(style, raw string) string {
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}
	switch style {
	case StyleTrafficLight:
		payload["happy_path"] = rewriteSteps(firstValue(payload, "happy_path", "happyPath", "success_path", "steps"))
		payload["break_path"] = rewriteSteps(firstValue(payload, "break_path", "breakPath", "fail_path", "failure_path"))
		copyAlias(payload, "success_line", "success", "ok_line")
		copyAlias(payload, "fail_line", "fail", "error_line")
	case StyleConveyor:
		copyAlias(payload, "packet_label", "packet", "label")
		payload["stations"] = rewriteSteps(firstValue(payload, "stations", "steps", "nodes"))
	case StyleBeforeAfter:
		payload["before"] = rewriteFields(payload["before"])
		payload["after"] = rewriteFields(payload["after"])
	case StyleStatePanel:
		payload["actions"] = rewriteActions(payload["actions"])
	case StyleFlipCards:
		payload["cards"] = rewriteCards(payload["cards"])
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return raw
	}
	return string(out)
}

func rewriteSteps(value any) []map[string]any {
	items, _ := value.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		switch step := item.(type) {
		case string:
			if strings.TrimSpace(step) != "" {
				out = append(out, map[string]any{"label": step, "detail": step})
			}
		case map[string]any:
			label := firstString(step, "label", "name", "title", "station")
			detail := firstString(step, "detail", "description", "text", "note", "summary")
			if label == "" {
				label = detail
			}
			if label == "" {
				continue
			}
			if detail == "" {
				detail = label
			}
			out = append(out, map[string]any{"label": label, "detail": detail})
		}
	}
	return out
}

func rewriteFields(value any) []map[string]any {
	items, _ := value.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		field, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key := firstString(field, "key", "name", "label")
		val := firstString(field, "value", "val", "text")
		if key == "" {
			continue
		}
		changed, _ := field["changed"].(bool)
		out = append(out, map[string]any{"key": key, "value": val, "changed": changed})
	}
	return out
}

func rewriteActions(value any) []map[string]any {
	items, _ := value.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		action, ok := item.(map[string]any)
		if !ok {
			continue
		}
		label := firstString(action, "label", "name", "title")
		from := firstString(action, "from", "source")
		to := firstString(action, "to", "target")
		note := firstString(action, "note", "detail", "description")
		if label == "" || from == "" || to == "" {
			continue
		}
		out = append(out, map[string]any{"label": label, "from": from, "to": to, "note": note})
	}
	return out
}

func rewriteCards(value any) []map[string]any {
	items, _ := value.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		card, ok := item.(map[string]any)
		if !ok {
			continue
		}
		heading := firstString(card, "heading", "title", "name")
		points := stringList(card["points"])
		if len(points) == 0 {
			points = stringList(card["items"])
		}
		out = append(out, map[string]any{"heading": heading, "points": points})
	}
	return out
}

func firstValue(payload map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := payload[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func copyAlias(payload map[string]any, dest string, aliases ...string) {
	if firstString(payload, dest) != "" {
		return
	}
	if value := firstString(payload, aliases...); value != "" {
		payload[dest] = value
	}
}

func firstString(payload map[string]any, keys ...string) string {
	for _, key := range keys {
		switch value := payload[key].(type) {
		case string:
			if strings.TrimSpace(value) != "" {
				return value
			}
		}
	}
	return ""
}

func stringList(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			out = append(out, text)
		}
	}
	return out
}
