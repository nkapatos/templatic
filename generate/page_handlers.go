package generate

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

type goSymbol struct {
	dir  string
	name string
}

type goFileInfo struct {
	dir     string
	file    *ast.File
	imports map[string]string
}

type funcInfo struct {
	decl *ast.FuncDecl
	file *goFileInfo
}

func findPageComponents(root, module string, p *prepared) ([]*compInfo, error) {
	index := map[goSymbol]*compInfo{}
	for _, ci := range p.comps {
		index[goSymbol{ci.dir, ci.name}] = ci
	}
	fset := token.NewFileSet()
	var files []*goFileInfo
	funcs := map[goSymbol]*funcInfo{}
	err := filepath.WalkDir(root, func(fp string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDir(d.Name()) && fp != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(fp, ".go") || strings.HasSuffix(fp, "_templ.go") || strings.HasSuffix(fp, "_tc.go") || strings.HasSuffix(fp, "_test.go") {
			return nil
		}
		f, err := goparser.ParseFile(fset, fp, nil, 0)
		if err != nil {
			return nil // compiler reports syntax errors; generation continues
		}
		gi := &goFileInfo{dir: filepath.Dir(fp), file: f, imports: goImports(f, root, module)}
		files = append(files, gi)
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil {
				continue
			}
			funcs[goSymbol{gi.dir, fd.Name.Name}] = &funcInfo{decl: fd, file: gi}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var roots []*compInfo
	seen := map[*compInfo]bool{}
	add := func(ci *compInfo) {
		if ci != nil && !seen[ci] {
			seen[ci] = true
			roots = append(roots, ci)
		}
	}
	resolveCall := func(fun ast.Expr, gi *goFileInfo) goSymbol {
		switch x := fun.(type) {
		case *ast.Ident:
			return goSymbol{gi.dir, x.Name}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if path, ok := gi.imports[id.Name]; ok {
					if dir, ok := resolveImportDir(root, module, path); ok {
						return goSymbol{dir, x.Sel.Name}
					}
				}
			}
		}
		return goSymbol{}
	}
	visitedFuncs := map[*funcInfo]bool{}
	var visitBody func(*ast.BlockStmt, *goFileInfo, map[*compInfo]bool)
	var visitExpr func(ast.Expr, *goFileInfo, map[*compInfo]bool)
	visitExpr = func(e ast.Expr, gi *goFileInfo, local map[*compInfo]bool) {
		switch x := e.(type) {
		case *ast.CallExpr:
			symbol := resolveCall(x.Fun, gi)
			if ci := index[symbol]; ci != nil {
				local[ci] = true
				return
			}
			if fn := funcs[symbol]; fn != nil && !visitedFuncs[fn] {
				visitedFuncs[fn] = true
				visitBody(fn.decl.Body, fn.file, local)
			}
			for _, a := range x.Args {
				visitExpr(a, gi, local)
			}
		case *ast.ParenExpr:
			visitExpr(x.X, gi, local)
		case *ast.UnaryExpr:
			visitExpr(x.X, gi, local)
		case *ast.CompositeLit:
			for _, el := range x.Elts {
				visitExpr(el, gi, local)
			}
		case *ast.KeyValueExpr:
			visitExpr(x.Value, gi, local)
		case *ast.SelectorExpr:
			// method call / field read
		}
	}
	visitBody = func(b *ast.BlockStmt, gi *goFileInfo, local map[*compInfo]bool) {
		if b == nil {
			return
		}
		ast.Inspect(b, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				visitExpr(e, gi, local)
				return false
			}
			return true
		})
	}
	scanFile := func(gi *goFileInfo) {
		// Local variables holding a component call, such as `c := roomPage(...)`,
		// resolve at the Handler call that uses them.
		vars := map[string]*compInfo{}
		var resolveExpr func(ast.Expr) *compInfo
		resolveExpr = func(e ast.Expr) *compInfo {
			switch x := e.(type) {
			case *ast.ParenExpr:
				return resolveExpr(x.X)
			case *ast.Ident:
				return vars[x.Name]
			case *ast.CallExpr:
				return index[resolveCall(x.Fun, gi)]
			}
			return nil
		}
		ast.Inspect(gi.file, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, lhs := range as.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok || i >= len(as.Rhs) {
					continue
				}
				if ci := resolveExpr(as.Rhs[i]); ci != nil {
					vars[id.Name] = ci
				}
			}
			return true
		})
		ast.Inspect(gi.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			ip, ok := gi.imports[id.Name]
			if !ok || (ip != "github.com/a-h/templ" && ip != "github.com/nkapatos/templatic/templ" && ip != "github.com/nkapatos/templatic/templc") {
				return true
			}
			if sel.Sel.Name != "Handler" {
				return true
			}
			if len(call.Args) == 0 {
				return true
			}
			local := map[*compInfo]bool{}
			if id, ok := call.Args[0].(*ast.Ident); ok {
				if ci := vars[id.Name]; ci != nil {
					add(ci)
				}
				return true
			}
			visitExpr(call.Args[0], gi, local)
			for ci := range local {
				add(ci)
			}
			return true
		})
	}
	for _, gi := range files {
		scanFile(gi)
	}
	// Handlers may also be declared in top-level Go blocks of .templ files.
	for _, u := range p.units {
		dir := filepath.Dir(u.pf.abs)
		for _, node := range u.pf.tf.Nodes {
			expr, ok := node.(*parser.TemplateFileGoExpression)
			if !ok {
				continue
			}
			f, err := goparser.ParseFile(fset, u.pf.abs, "package p\n"+expr.Expression.Value, 0)
			if err != nil {
				continue
			}
			scanFile(&goFileInfo{dir: dir, file: f, imports: u.pf.imports})
		}
	}
	slices.SortFunc(roots, func(a, b *compInfo) int { return strings.Compare(componentID(a, root), componentID(b, root)) })
	return roots, nil
}
