package renderer

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"sync"
	"time"

	"spinloop-mcp/internal/ui"
)

//go:embed templates/*.html
var templateFS embed.FS

type Page struct {
	Title      string
	Style      string
	StyleLabel string
	Summary    string
	Payload    any
}

type CatalogPage struct {
	Articles []Article
	Status   Status
}

var (
	tmplOnce sync.Once
	tmpl     *template.Template
	tmplErr  error
)

func RenderToy(style, title, summary string, payload any) ([]byte, error) {
	t, err := templates()
	if err != nil {
		return nil, err
	}
	page := Page{
		Title:      title,
		Style:      style,
		StyleLabel: styleLabel(style),
		Summary:    summary,
		Payload:    payload,
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, style+".html", page); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderCatalog(articles []Article, status Status) ([]byte, error) {
	t, err := templates()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "index.html", CatalogPage{Articles: articles, Status: status}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func templates() (*template.Template, error) {
	tmplOnce.Do(func() {
		tmpl, tmplErr = template.New("spinloop").Funcs(template.FuncMap{
			"styleLabel": styleLabel,
			"formatTime": formatTime,
			"css":        ui.CSS,
		}).ParseFS(templateFS, "templates/*.html")
	})
	return tmpl, tmplErr
}

func formatTime(raw string) string {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.Format("Jan 2, 15:04")
}

func styleLabel(style string) string {
	switch style {
	case StyleTrafficLight:
		return "Traffic Light"
	case StyleConveyor:
		return "Conveyor"
	case StyleBeforeAfter:
		return "Before / After"
	case StyleStatePanel:
		return "State Panel"
	case StyleFlipCards:
		return "Flip Cards"
	default:
		return style
	}
}

func SamplePayload(style string) (any, string, error) {
	switch style {
	case StyleTrafficLight:
		raw := `{"title":"Token refresh","happy_path":[{"label":"Read cookie","detail":"Session cookie is present"},{"label":"Check expiry","detail":"Access token still valid"},{"label":"Allow request","detail":"Handler continues"},{"label":"Return 200","detail":"Caller gets payload"}],"break_path":[{"label":"Read cookie","detail":"Session cookie is present"},{"label":"Check expiry","detail":"Access token expired"},{"label":"Refresh fails","detail":"Refresh token revoked"},{"label":"Return 401","detail":"Client must login again"}],"success_line":"Valid session continues without a refresh.","fail_line":"Expired session dies when refresh is rejected."}`
		return Parse(style, raw, "Token refresh")
	case StyleConveyor:
		raw := `{"title":"Token refresh","packet_label":"session","stations":[{"label":"Read cookie","detail":"Load session from request"},{"label":"Check expiry","detail":"Compare exp with clock"},{"label":"Call refresh","detail":"Swap refresh token"},{"label":"Store token","detail":"Write new cookie"}]}`
		return Parse(style, raw, "Token refresh")
	case StyleBeforeAfter:
		raw := `{"title":"Token refresh","before":[{"key":"access","value":"expired"},{"key":"refresh","value":"present"},{"key":"user","value":"ken"}],"after":[{"key":"access","value":"fresh jwt","changed":true},{"key":"refresh","value":"rotated","changed":true},{"key":"user","value":"ken","changed":false},{"key":"exp","value":"+15m","changed":true}]}`
		return Parse(style, raw, "Token refresh")
	case StyleStatePanel:
		raw := `{"title":"Token refresh","states":["Idle","Running","Failed","Done"],"initial":"Idle","actions":[{"label":"Start refresh","from":"Idle","to":"Running","note":"Refresh call in flight"},{"label":"Succeed","from":"Running","to":"Done","note":"New access token stored"},{"label":"Reject","from":"Running","to":"Failed","note":"Refresh token revoked"}]}`
		return Parse(style, raw, "Token refresh")
	case StyleFlipCards:
		raw := `{"title":"Token refresh","cards":[{"heading":"What Changed","points":["Refresh moved server-side","Cookie is HttpOnly"]},{"heading":"Hidden Assumptions","points":["Clock skew under 30s","Refresh token still stored"]},{"heading":"Where to Check First","points":["401 retry loop","Set-Cookie header"]}]}`
		return Parse(style, raw, "Token refresh")
	default:
		return nil, "", fmt.Errorf("unknown style %q", style)
	}
}
