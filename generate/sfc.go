package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	goparser "go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/a-h/templ/generator"
	parser "github.com/a-h/templ/parser/v2"
	"github.com/evanw/esbuild/pkg/api"
	"golang.org/x/mod/modfile"
)

// BuildOptions configure one single-file-component build.
type BuildOptions struct {
	// Root is the module root containing the .templ sources and go.mod; default ".".
	Root string
}

// component is one generated client component.
type component struct {
	File      string
	Component string
	Name      string
	Script    string
	CSS       string
}

type parsedFile struct {
	abs     string
	rel     string
	tf      *parser.TemplateFile
	imports map[string]string
}

type compInfo struct {
	comp       *parser.HTMLTemplate
	file       *parsedFile
	name       string
	dir        string
	kept       []parser.Node
	ownScripts []string
	ownStyles  []string
	refs       []*compInfo
	hasMarkup  bool
}

// Build compiles templatic single-file components: it reads each .templ file
// with templ's parser, emits Go with templ's generator, and emits one client
// module per component with script or style plus a bundled app.js and app.css.
// Script and style resources of composed resource-only components bubble up to
// the component whose markup composes them.
func Build(opts BuildOptions) error {
	root := opts.Root
	if root == "" {
		root = "."
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}

	files, err := findTemplFiles(root)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("generate: no .templ files under %s", root)
	}

	modulePath, err := modulePathAt(root)
	if err != nil {
		return err
	}

	var parsed []*parsedFile
	index := map[string]*compInfo{}
	var comps []*compInfo
	for _, rel := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		tf, err := parser.Parse(abs)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		pf := &parsedFile{abs: abs, rel: rel, tf: tf, imports: templImports(tf)}
		parsed = append(parsed, pf)
		for _, node := range tf.Nodes {
			comp, ok := node.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			keep, scripts, styles, err := takeComponentResources(comp.Children)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", rel, componentName(comp), err)
			}
			comp.Children = keep
			ci := &compInfo{
				comp:       comp,
				file:       pf,
				name:       componentName(comp),
				dir:        filepath.Dir(abs),
				kept:       keep,
				ownScripts: scripts,
				ownStyles:  styles,
			}
			key := ci.dir + "\x00" + ci.name
			if prev, dup := index[key]; dup {
				return fmt.Errorf("%s: %s: component already declared in %s", rel, ci.name, prev.file.rel)
			}
			index[key] = ci
			comps = append(comps, ci)
		}
	}

	for _, ci := range comps {
		ci.refs = compositionRefs(ci, index, root, modulePath)
	}
	markupMemo := map[*compInfo]bool{}
	for _, ci := range comps {
		ci.hasMarkup = componentHasMarkup(ci, markupMemo, map[*compInfo]bool{})
	}

	var components []component
	seenNames := map[string]*compInfo{}
	for _, ci := range comps {
		if !ci.hasMarkup {
			ci.comp.Children = nil
			continue
		}
		scripts, styles := effectiveResources(ci)
		if len(scripts) == 0 && len(styles) == 0 {
			continue
		}
		name := kebab(ci.name)
		if prev, dup := seenNames[name]; dup {
			return fmt.Errorf("%s: %s: generated component name %q is already used by %s (%s)", ci.file.rel, ci.name, name, prev.file.rel, prev.name)
		}
		seenNames[name] = ci
		markComponentRoot(ci, name, index, root, modulePath)
		components = append(components, component{
			File:      ci.file.rel,
			Component: ci.name,
			Name:      name,
			Script:    strings.Join(scripts, "\n\n"),
			CSS:       strings.Join(styles, "\n"),
		})
	}

	for _, pf := range parsed {
		var out bytes.Buffer
		if _, err := generator.Generate(pf.tf, &out,
			generator.WithVersion(templVersion),
			generator.WithFileName(filepath.ToSlash(pf.rel)),
		); err != nil {
			return fmt.Errorf("%s: %w", pf.rel, err)
		}
		generated := rewriteTemplImports(out.Bytes())
		formatted, err := format.Source(generated)
		if err != nil {
			return fmt.Errorf("%s: format generated Go: %w", pf.rel, err)
		}
		goPath := strings.TrimSuffix(pf.abs, ".templ") + "_templ.go"
		if err := writeAtomic(goPath, formatted); err != nil {
			return err
		}
	}

	slices.SortFunc(components, func(a, b component) int { return strings.Compare(a.Name, b.Name) })
	return writeClient(root, components)
}

// markComponentRoot puts the generated hydration marker on the component's
// single root element, or wraps multiple roots in a marker div.
func markComponentRoot(ci *compInfo, name string, index map[string]*compInfo, root, modulePath string) {
	attr := &parser.ConstantAttribute{
		Key:   parser.ConstantAttributeKey{Name: "data-tc-component"},
		Value: name,
	}
	var roots []parser.Node
	for _, n := range ci.kept {
		switch x := n.(type) {
		case *parser.Whitespace, *parser.GoComment, *parser.HTMLComment:
			continue
		case *parser.TemplElementExpression:
			if len(x.Children) == 0 {
				if target := resolveComponentExpr(ci, x.Expression.Value, index, root, modulePath); target != nil && !target.hasMarkup {
					continue
				}
			}
		case *parser.CallTemplateExpression:
			if target := resolveComponentExpr(ci, x.Expression.Value, index, root, modulePath); target != nil && !target.hasMarkup {
				continue
			}
		}
		roots = append(roots, n)
	}
	if len(roots) == 1 {
		if el, ok := roots[0].(*parser.Element); ok {
			el.Attributes = append(el.Attributes, attr)
			return
		}
	}
	ci.comp.Children = []parser.Node{
		&parser.Element{
			Name:       "div",
			Attributes: []parser.Attribute{attr},
			Children:   ci.kept,
		},
	}
}

func modulePathAt(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("generate: read go.mod: %w", err)
	}
	return modfile.ModulePath(data), nil
}

func templImports(tf *parser.TemplateFile) map[string]string {
	imports := map[string]string{}
	for _, node := range tf.Nodes {
		expr, ok := node.(*parser.TemplateFileGoExpression)
		if !ok {
			continue
		}
		f, err := goparser.ParseFile(token.NewFileSet(), "", "package p\n"+expr.Expression.Value+"\n", goparser.ImportsOnly)
		if err != nil {
			continue
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			alias := path.Base(p)
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			if alias == "_" || alias == "." {
				continue
			}
			imports[alias] = p
		}
	}
	return imports
}

func resolveImportDir(root, modulePath, importPath string) (string, bool) {
	if modulePath == "" {
		return "", false
	}
	if importPath == modulePath {
		return root, true
	}
	prefix := modulePath + "/"
	if !strings.HasPrefix(importPath, prefix) {
		return "", false
	}
	dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(importPath, prefix)))
	if _, err := os.Stat(dir); err != nil {
		return "", false
	}
	return dir, true
}

func resolveComponentExpr(ci *compInfo, expr string, index map[string]*compInfo, root, modulePath string) *compInfo {
	qualifier, name, ok := calledComponent(expr)
	if !ok {
		return nil
	}
	dir := ci.dir
	if qualifier != "" {
		importPath, ok := ci.file.imports[qualifier]
		if !ok {
			return nil
		}
		var resolved bool
		dir, resolved = resolveImportDir(root, modulePath, importPath)
		if !resolved {
			return nil
		}
	}
	return index[dir+"\x00"+name]
}

func compositionRefs(ci *compInfo, index map[string]*compInfo, root, modulePath string) []*compInfo {
	var refs []*compInfo
	seen := map[*compInfo]bool{}
	walkNodes(ci.kept, func(n parser.Node) {
		var expr string
		switch x := n.(type) {
		case *parser.CallTemplateExpression:
			expr = x.Expression.Value
		case *parser.TemplElementExpression:
			expr = x.Expression.Value
		default:
			return
		}
		target := resolveComponentExpr(ci, expr, index, root, modulePath)
		if target == nil {
			refs = append(refs, nil)
			return
		}
		if seen[target] {
			return
		}
		seen[target] = true
		refs = append(refs, target)
	})
	return refs
}

func walkNodes(nodes []parser.Node, fn func(parser.Node)) {
	for _, n := range nodes {
		fn(n)
		if c, ok := n.(parser.CompositeNode); ok {
			walkNodes(c.ChildNodes(), fn)
		}
	}
}

func calledComponent(expr string) (qualifier, name string, ok bool) {
	e, err := goparser.ParseExpr(expr)
	if err != nil {
		return "", "", false
	}
	switch x := e.(type) {
	case *ast.Ident:
		return "", x.Name, true
	case *ast.CallExpr:
		switch fun := x.Fun.(type) {
		case *ast.Ident:
			return "", fun.Name, true
		case *ast.SelectorExpr:
			if id, ok := fun.X.(*ast.Ident); ok {
				return id.Name, fun.Sel.Name, true
			}
		}
	}
	return "", "", false
}

func componentHasMarkup(ci *compInfo, memo map[*compInfo]bool, visiting map[*compInfo]bool) bool {
	if v, ok := memo[ci]; ok {
		return v
	}
	if visiting[ci] {
		return false
	}
	visiting[ci] = true
	result := hasOwnMarkup(ci.kept)
	if !result {
		for _, ref := range ci.refs {
			if ref == nil || componentHasMarkup(ref, memo, visiting) {
				result = true
				break
			}
		}
	}
	delete(visiting, ci)
	memo[ci] = result
	return result
}

func hasOwnMarkup(nodes []parser.Node) bool {
	for _, n := range nodes {
		switch x := n.(type) {
		case *parser.Whitespace, *parser.GoComment, *parser.HTMLComment:
		case *parser.CallTemplateExpression:
		case *parser.TemplElementExpression:
			if hasOwnMarkup(x.Children) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func effectiveResources(ci *compInfo) (scripts, styles []string) {
	scripts = append(scripts, ci.ownScripts...)
	styles = append(styles, ci.ownStyles...)
	seen := map[*compInfo]bool{ci: true}
	for _, ref := range ci.refs {
		if ref != nil && !ref.hasMarkup {
			collectResourceOnly(ref, seen, &scripts, &styles)
		}
	}
	return scripts, styles
}

func collectResourceOnly(ci *compInfo, seen map[*compInfo]bool, scripts, styles *[]string) {
	if seen[ci] {
		return
	}
	seen[ci] = true
	*scripts = append(*scripts, ci.ownScripts...)
	*styles = append(*styles, ci.ownStyles...)
	for _, ref := range ci.refs {
		if ref != nil && !ref.hasMarkup {
			collectResourceOnly(ref, seen, scripts, styles)
		}
	}
}

func takeComponentResources(nodes []parser.Node) (keep []parser.Node, scripts, styles []string, err error) {
	keep = make([]parser.Node, 0, len(nodes))
	for _, n := range nodes {
		switch el := n.(type) {
		case *parser.ScriptElement:
			if !isInlineCodeScript(el) {
				keep = append(keep, n)
				continue
			}
			var sb strings.Builder
			for _, part := range el.Contents {
				if part.Value == nil {
					return nil, nil, nil, fmt.Errorf("script block uses Go interpolation; templatic component scripts take raw JS/TS")
				}
				sb.WriteString(*part.Value)
			}
			scripts = append(scripts, sb.String())
		case *parser.RawElement:
			if el.Name == "style" {
				styles = append(styles, el.Contents)
				continue
			}
			keep = append(keep, n)
		case *parser.Element:
			if el.Name == "style" {
				text, err := elementText(el)
				if err != nil {
					return nil, nil, nil, err
				}
				styles = append(styles, text)
				continue
			}
			children, sc, st, err := takeComponentResources(el.Children)
			if err != nil {
				return nil, nil, nil, err
			}
			el.Children = children
			scripts = append(scripts, sc...)
			styles = append(styles, st...)
			keep = append(keep, el)
		default:
			keep = append(keep, n)
		}
	}
	return keep, scripts, styles, nil
}

func isInlineCodeScript(el *parser.ScriptElement) bool {
	for _, attr := range el.Attributes {
		switch a := attr.(type) {
		case *parser.ConstantAttribute:
			key := a.Key.String()
			if key == "src" {
				return false
			}
			if key == "type" {
				switch strings.ToLower(strings.TrimSpace(a.Value)) {
				case "", "module", "text/javascript", "application/javascript":
				default:
					return false
				}
			}
		case *parser.ExpressionAttribute:
			switch a.Key.String() {
			case "src":
				return false
			case "type":
				return false
			}
		case *parser.BoolConstantAttribute:
			if a.Key.String() == "src" {
				return false
			}
		}
	}
	return true
}

// rewriteTemplImports points generated Go at templatic's façade so apps depend on
// templatic and not on templ directly.
func rewriteTemplImports(src []byte) []byte {
	src = bytes.ReplaceAll(src,
		[]byte(`"github.com/a-h/templ/runtime"`),
		[]byte(`"github.com/nkapatos/templatic/templ/runtime"`))
	src = bytes.ReplaceAll(src,
		[]byte(`"github.com/a-h/templ"`),
		[]byte(`"github.com/nkapatos/templatic/templ"`))
	return src
}

func kebab(name string) string {
	runes := []rune(name)
	var sb strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			prevLowerOrDigit := i > 0 && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]))
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if i > 0 && (prevLowerOrDigit || (nextLower && unicode.IsUpper(runes[i-1]))) {
				sb.WriteByte('-')
			}
			sb.WriteRune(unicode.ToLower(r))
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func writeClient(root string, components []component) error {
	genDir := filepath.Join(root, GenDir)
	componentsDir := filepath.Join(genDir, "components")
	if err := os.RemoveAll(componentsDir); err != nil {
		return err
	}
	if err := os.MkdirAll(componentsDir, 0o755); err != nil {
		return err
	}

	var entry strings.Builder
	entry.WriteString("// @tc-generated: overwritten by templatic generate from the component templates.\n\n")
	for i, c := range components {
		if strings.TrimSpace(c.CSS) != "" {
			if err := writeGenerated(filepath.Join(componentsDir, c.Name+".css"), c.CSS); err != nil {
				return err
			}
		}
		if err := writeGenerated(filepath.Join(componentsDir, c.Name+".ts"), componentTS(c)); err != nil {
			return err
		}
		fmt.Fprintf(&entry, "import * as mod%d from \"./components/%s.ts\";\n", i, c.Name)
	}
	entry.WriteString("\nconst components = [\n")
	for i, c := range components {
		fmt.Fprintf(&entry, "\t{ marker: %q, mount: mod%d.mount },\n", c.Name, i)
	}
	entry.WriteString("];\n\n")
	entry.WriteString("function boot(): void {\n")
	entry.WriteString("\tfor (const component of components) {\n")
	entry.WriteString("\t\tconst roots = document.querySelectorAll<HTMLElement>(`[data-tc-component=\"${component.marker}\"]`);\n")
	entry.WriteString("\t\tfor (const root of roots) component.mount(root);\n")
	entry.WriteString("\t}\n}\n\n")
	entry.WriteString("if (document.readyState === \"loading\") {\n\tdocument.addEventListener(\"DOMContentLoaded\", boot);\n} else {\n\tboot();\n}\n")
	entryPath := filepath.Join(genDir, "app.ts")
	if err := writeGenerated(entryPath, entry.String()); err != nil {
		return err
	}

	distDir := filepath.Join(genDir, "dist")
	if err := os.RemoveAll(distDir); err != nil {
		return err
	}
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return err
	}

	result := api.Build(api.BuildOptions{
		EntryPoints: []string{entryPath},
		Bundle:      true,
		Format:      api.FormatESModule,
		Outdir:      distDir,
		EntryNames:  "[name]",
		AssetNames:  "[name]",
		LogLevel:    api.LogLevelSilent,
		Write:       true,
	})
	if len(result.Errors) > 0 {
		msgs := make([]string, len(result.Errors))
		for i, e := range result.Errors {
			msgs[i] = e.Text
			if e.Location != nil {
				msgs[i] = fmt.Sprintf("%s:%d:%d: %s", e.Location.File, e.Location.Line, e.Location.Column, e.Text)
			}
		}
		return fmt.Errorf("generate: bundle: %s", strings.Join(msgs, "; "))
	}
	return nil
}

func componentTS(c component) string {
	var sb strings.Builder
	sb.WriteString("// @tc-generated: overwritten by templatic generate from the component template.\n\n")
	if strings.TrimSpace(c.CSS) != "" {
		fmt.Fprintf(&sb, "import \"./%s.css\";\n", c.Name)
	}
	sb.WriteString("\n")
	if strings.TrimSpace(c.Script) == "" {
		sb.WriteString("export function mount(_root: HTMLElement): void {}\n")
		return sb.String()
	}
	sb.WriteString("export function mount(root: HTMLElement): void {\n")
	sb.WriteString(indentLines(strings.TrimSpace(c.Script), "\t"))
	sb.WriteString("\n}\n")
	return sb.String()
}

func indentLines(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		if strings.TrimSpace(lines[i]) != "" {
			lines[i] = prefix + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}
