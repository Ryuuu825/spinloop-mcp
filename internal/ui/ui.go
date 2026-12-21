package ui

import (
	"embed"
	"html/template"
)

//go:embed pico.min.css app.css mermaid.min.js
var files embed.FS

func CSS() template.CSS {
	pico, err := files.ReadFile("pico.min.css")
	if err != nil {
		return ""
	}
	app, err := files.ReadFile("app.css")
	if err != nil {
		return template.CSS(pico)
	}
	return template.CSS(string(pico) + "\n" + string(app))
}

func MermaidJS() []byte {
	raw, err := files.ReadFile("mermaid.min.js")
	if err != nil {
		return nil
	}
	return raw
}
