package ui

import (
	"embed"
	"html/template"
)

//go:embed pico.min.css app.css mermaid.min.js marked.min.js purify.min.js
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
	return embeddedJS("mermaid.min.js")
}

func MarkedJS() []byte {
	return embeddedJS("marked.min.js")
}

func PurifyJS() []byte {
	return embeddedJS("purify.min.js")
}

func embeddedJS(name string) []byte {
	raw, err := files.ReadFile(name)
	if err != nil {
		return nil
	}
	return raw
}
