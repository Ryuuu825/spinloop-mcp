package sysmap

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type Node struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	File      string `json:"file"`
	Name      string `json:"name"`
	Signature string `json:"signature,omitempty"`
	Summary   string `json:"summary"`
	Text      string `json:"text"`
	Excerpt   string `json:"excerpt,omitempty"`
	Start     int    `json:"start,omitempty"`
	End       int    `json:"end,omitempty"`
}

type WorkspaceLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type Map struct {
	Root       string          `json:"root"`
	Name       string          `json:"name"`
	Brief      string          `json:"brief"`
	Start      string          `json:"start"`
	System     QA              `json:"system"`
	Changes    QA              `json:"changes"`
	Files      []FileGuide     `json:"files"`
	Nodes      []Node          `json:"nodes"`
	Mermaid    string          `json:"mermaid"`
	Fallback   bool            `json:"fallback"`
	Workspaces []WorkspaceLink `json:"workspaces,omitempty"`
}

func FindRoot() string {
	var starts []string
	if cwd, err := os.Getwd(); err == nil {
		starts = append(starts, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, start := range starts {
		dir := start
		for i := 0; i < 8; i++ {
			if looksLikeRoot(dir) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

func looksLikeRoot(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err == nil {
		return true
	}
	_, err := os.Stat(filepath.Join(dir, "README.md"))
	return err == nil
}

func Build(root string) Map {
	out := Map{
		Root:    root,
		Name:    workspaceName(root),
		Brief:   workspaceBrief(root),
		Start:   workspaceStart(root),
		System:  Workspace5W1H(root),
		Changes: WorkspaceChange5W1H(root),
		Mermaid: FlowMermaid(root),
	}
	if root == "" {
		out.Fallback = true
		return out
	}
	nodes := indexWorkspace(root)
	if len(nodes) == 0 {
		out.Fallback = true
		return out
	}
	out.Nodes = nodes
	out.Files = guidesFromNodes(root, nodes)
	return out
}

func guidesFromNodes(root string, nodes []Node) []FileGuide {
	seen := map[string]bool{}
	files := make([]FileGuide, 0)
	for _, node := range nodes {
		if node.Kind != "file" || seen[node.File] {
			continue
		}
		seen[node.File] = true
		guide := fileGuide(node.File)
		if node.Summary != "" && (guide.Role == "" || guide.Role == "Workspace source file.") {
			guide.Role = node.Summary
		}
		guide.Excerpt = node.Excerpt
		if guide.Excerpt == "" {
			guide.Excerpt = clipChunk(readSourceFile(root, node.File))
		}
		files = append(files, guide)
	}
	return files
}

func indexWorkspace(root string) []Node {
	var files []Node
	var extras []Node
	for _, rel := range listSourceFiles(root) {
		text := readSourceFile(root, rel)
		if strings.TrimSpace(text) == "" {
			continue
		}
		var fileNodes []Node
		if strings.HasSuffix(rel, ".go") {
			parsed, err := parseGoSource(root, rel, text)
			if err == nil && len(parsed) > 0 {
				fileNodes = parsed
			}
		}
		if len(fileNodes) == 0 {
			fileNodes = chunkTextFile(rel, text)
		}
		for _, node := range fileNodes {
			if node.Kind == "file" {
				files = append(files, node)
				continue
			}
			extras = append(extras, node)
		}
	}
	nodes := append(files, extras...)
	if len(nodes) > maxAskChunks {
		nodes = nodes[:maxAskChunks]
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].File == nodes[j].File {
			if nodes[i].Start == nodes[j].Start {
				return nodes[i].Name < nodes[j].Name
			}
			return nodes[i].Start < nodes[j].Start
		}
		return nodes[i].File < nodes[j].File
	})
	return nodes
}

func parseGoSource(root, rel, text string) ([]Node, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), text, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	lead := fileLead(text)
	if lead == "" {
		lead = fileGuide(rel).Role
	}
	lines := strings.Split(text, "\n")
	headerEnd := len(lines)
	header := clipFileExcerpt(text)
	if len(lines) > 220 {
		headerEnd = 40
		if file.Name != nil {
			headerEnd = fset.Position(file.Package).Line + 24
		}
		header = clipChunk(sliceLines(text, 1, headerEnd))
	}
	nodes := []Node{{
		ID:      "file:" + rel,
		Kind:    "file",
		File:    rel,
		Name:    rel,
		Summary: lead,
		Excerpt: header,
		Start:   1,
		End:     headerEnd,
		Text:    strings.TrimSpace(rel + "\n" + lead + "\n" + header),
	}}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok {
			nodes = append(nodes, declNodes(fset, rel, text, gen)...)
			continue
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil {
			continue
		}
		start := fset.Position(fn.Pos()).Line
		end := fset.Position(fn.End()).Line
		excerpt := clipChunk(sliceLines(text, start, end))
		name := fn.Name.Name
		sig := funcSignature(fn)
		summary := FunctionSummary(rel, name)
		if summary == "" && fn.Doc != nil {
			summary = strings.TrimSpace(fn.Doc.Text())
		}
		if summary == "" {
			summary = firstUsefulLine(excerpt)
		}
		nodes = append(nodes, Node{
			ID:        "func:" + rel + ":" + name,
			Kind:      "func",
			File:      rel,
			Name:      name,
			Signature: sig,
			Summary:   summary,
			Excerpt:   excerpt,
			Start:     start,
			End:       end,
			Text:      strings.TrimSpace(rel + "\n" + name + "\n" + sig + "\n" + excerpt),
		})
	}
	return nodes, nil
}

func declNodes(fset *token.FileSet, rel, text string, gen *ast.GenDecl) []Node {
	var nodes []Node
	for _, spec := range gen.Specs {
		name := ""
		switch item := spec.(type) {
		case *ast.TypeSpec:
			if item.Name != nil {
				name = item.Name.Name
			}
		case *ast.ValueSpec:
			if len(item.Names) > 0 {
				name = item.Names[0].Name
			}
		}
		if name == "" {
			continue
		}
		start := fset.Position(spec.Pos()).Line
		end := fset.Position(spec.End()).Line
		excerpt := clipChunk(sliceLines(text, start, end))
		kind := "decl"
		nodes = append(nodes, Node{
			ID:      kind + ":" + rel + ":" + name,
			Kind:    kind,
			File:    rel,
			Name:    name,
			Summary: firstUsefulLine(excerpt),
			Excerpt: excerpt,
			Start:   start,
			End:     end,
			Text:    strings.TrimSpace(rel + "\n" + name + "\n" + excerpt),
		})
	}
	return nodes
}

func clipFileExcerpt(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= maxFileExcerpt {
		return text
	}
	return string([]rune(text)[:maxFileExcerpt]) + "\n…"
}

func chunkTextFile(rel, text string) []Node {
	lead := fileLead(text)
	lines := strings.Split(text, "\n")
	nodes := []Node{{
		ID:      "file:" + rel,
		Kind:    "file",
		File:    rel,
		Name:    rel,
		Summary: lead,
		Excerpt: clipChunk(sliceLines(text, 1, 24)),
		Start:   1,
		End:     min(24, len(lines)),
		Text:    strings.TrimSpace(rel + "\n" + lead + "\n" + clipChunk(sliceLines(text, 1, 24))),
	}}
	const window = 36
	const step = 28
	for start := 1; start <= len(lines); start += step {
		end := start + window - 1
		if end > len(lines) {
			end = len(lines)
		}
		excerpt := clipChunk(strings.Join(lines[start-1:end], "\n"))
		if excerpt == "" {
			continue
		}
		if start == 1 && end <= 24 {
			if end == len(lines) {
				break
			}
			continue
		}
		nodes = append(nodes, Node{
			ID:      "chunk:" + rel + ":" + itoa(start),
			Kind:    "chunk",
			File:    rel,
			Name:    rel,
			Summary: firstUsefulLine(excerpt),
			Excerpt: excerpt,
			Start:   start,
			End:     end,
			Text:    strings.TrimSpace(rel + "\n" + excerpt),
		})
		if end == len(lines) {
			break
		}
	}
	return nodes
}

func sliceLines(text string, start, end int) string {
	lines := strings.Split(text, "\n")
	if start < 1 {
		start = 1
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start > end || start > len(lines) {
		return ""
	}
	return strings.Join(lines[start-1:end], "\n")
}

func fileGuide(path string) FileGuide {
	for _, guide := range FileGuides() {
		if guide.Path == path {
			return guide
		}
	}
	return FileGuide{Path: path, Role: "Workspace source file.", Algorithm: "Read the excerpt from this file.", Reads: []string{"workspace"}, Writes: []string{"workspace"}}
}

func funcSignature(fn *ast.FuncDecl) string {
	var b strings.Builder
	b.WriteString("func ")
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		b.WriteString("(")
		b.WriteString(exprString(fn.Recv.List[0].Type))
		b.WriteString(") ")
	}
	b.WriteString(fn.Name.Name)
	b.WriteString("()")
	return b.String()
}

func exprString(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.StarExpr:
		return "*" + exprString(v.X)
	case *ast.SelectorExpr:
		return exprString(v.X) + "." + v.Sel.Name
	default:
		return "recv"
	}
}

func FlowMermaid(root string) string {
	if graph := importMermaid(root); graph != "" {
		return graph
	}
	name := workspaceName(root)
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	b.WriteString("  Workspace[\"")
	b.WriteString(name)
	b.WriteString("\"]\n")
	for _, entry := range topEntries(root) {
		id := mermaidID(entry)
		b.WriteString("  Workspace --> ")
		b.WriteString(id)
		b.WriteString("[\"")
		b.WriteString(entry)
		b.WriteString("\"]\n")
	}
	return strings.TrimSpace(b.String())
}

func importMermaid(root string) string {
	mod := modulePath(root)
	if mod == "" {
		return ""
	}
	edges := map[string]map[string]bool{}
	for _, rel := range listSourceFiles(root) {
		if !strings.HasSuffix(rel, ".go") {
			continue
		}
		from := packageDir(rel)
		text := readSourceFile(root, rel)
		for _, imp := range goImports(text) {
			if !strings.HasPrefix(imp, mod+"/") && imp != mod {
				continue
			}
			to := strings.TrimPrefix(strings.TrimPrefix(imp, mod), "/")
			if to == "" {
				to = filepath.Base(mod)
			}
			if from == "" || to == "" || from == to {
				continue
			}
			if edges[from] == nil {
				edges[from] = map[string]bool{}
			}
			edges[from][to] = true
		}
	}
	if len(edges) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	seen := map[string]bool{}
	writeNode := func(name string) {
		id := mermaidID(name)
		if seen[id] {
			return
		}
		seen[id] = true
		b.WriteString("  ")
		b.WriteString(id)
		b.WriteString("[\"")
		b.WriteString(name)
		b.WriteString("\"]\n")
	}
	froms := make([]string, 0, len(edges))
	for from := range edges {
		froms = append(froms, from)
	}
	sort.Strings(froms)
	for _, from := range froms {
		tos := make([]string, 0, len(edges[from]))
		for to := range edges[from] {
			tos = append(tos, to)
		}
		sort.Strings(tos)
		writeNode(from)
		for _, to := range tos {
			writeNode(to)
			b.WriteString("  ")
			b.WriteString(mermaidID(from))
			b.WriteString(" --> ")
			b.WriteString(mermaidID(to))
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func modulePath(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

func packageDir(rel string) string {
	dir := filepath.ToSlash(filepath.Dir(rel))
	if dir == "." {
		return filepath.Base(rel)
	}
	return dir
}

func goImports(text string) []string {
	var out []string
	inBlock := false
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "import (") {
			inBlock = true
			continue
		}
		if inBlock {
			if trim == ")" {
				inBlock = false
				continue
			}
			if path := quotedImport(trim); path != "" {
				out = append(out, path)
			}
			continue
		}
		if strings.HasPrefix(trim, "import ") {
			if path := quotedImport(trim); path != "" {
				out = append(out, path)
			}
		}
	}
	return out
}

func quotedImport(line string) string {
	start := strings.Index(line, "\"")
	end := strings.LastIndex(line, "\"")
	if start < 0 || end <= start {
		return ""
	}
	return line[start+1 : end]
}

func mermaidID(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('_')
	}
	if b.Len() == 0 {
		return "item"
	}
	return b.String()
}
