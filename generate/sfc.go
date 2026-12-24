package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/nkapatos/templatic/internal/templcsyntax"
	"golang.org/x/mod/modfile"
)

type parsedFile struct {
	abs       string
	rel       string
	tf        *templcsyntax.File
	imports   map[string]string
	templatic bool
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
	navigation bool
}

func modulePathAt(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("generate: read go.mod: %w", err)
	}
	return modfile.ModulePath(data), nil
}

func templImports(tf *parser.TemplateFile, root, module string) map[string]string {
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
		maps.Copy(imports, goImports(f, root, module))
	}
	return imports
}

func packageNameIn(dir string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := goparser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, goparser.PackageClauseOnly)
		if err == nil {
			return f.Name.Name
		}
	}
	return ""
}

func goImports(f *ast.File, root, module string) map[string]string {
	imports := map[string]string{}
	for _, imp := range f.Imports {
		ip, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(ip)
		if imp.Name != nil {
			name = imp.Name.Name
		} else if dir, ok := resolveImportDir(root, module, ip); ok {
			if declared := packageNameIn(dir); declared != "" {
				name = declared
			}
		}
		if name != "_" && name != "." {
			imports[name] = ip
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

func indentLines(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		if strings.TrimSpace(lines[i]) != "" {
			lines[i] = prefix + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}
