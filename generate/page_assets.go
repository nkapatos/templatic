package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/nkapatos/templatic/internal/templcsyntax"
)

// Page is one page entry generated for a component rendered through templ.Handler.
type Page struct {
	ID         string
	Component  string
	File       string
	Components []string
}

// clientComponent is a non-pragma component with script and/or style resources.
type liveClientParam struct {
	Name       string
	TSType     string
	ElemGoType string
}

type clientComponent struct {
	ID          string
	Component   string
	Name        string
	File        string
	Dir         string
	Script      string
	CSS         string
	Params      []goParam
	PropsType   string
	PropsParam  string
	Tag         string // custom element tag for scripted components
	ScriptFile  string // GenDir-relative slash path
	StyleFile   string // GenDir-relative slash path
	TypesFile   string // GenDir-relative slash path, when PropsType is a struct
	HasScript   bool
	HasStyle    bool
	Bindings    []clientBinding   // declarative bindings lowered from template directives
	LiveParams  []liveClientParam // *live.Cell parameters exposed as client signals
	propsMarker string            // helper call expression inserted at the root, if any
}

type sourceUnit struct {
	pf        *parsedFile
	templatic bool
	islands   map[int]Island
	extra     []string
	ciByNode  map[int]*compInfo
}

type prepared struct {
	root       string
	module     string
	units      []*sourceUnit
	comps      []*compInfo
	client     []*clientComponent
	byComp     map[*compInfo]*clientComponent
	pages      []*pageSpec
	pageByCi   map[*compInfo]*pageSpec
	clientDir  string // root-relative generated components dir under GenDir
	islandByCi map[*compInfo]bool
}

type pageSpec struct {
	ID        string
	ci        *compInfo
	spec      Page
	comps     []string
	file      string // GenDir-relative slash path
	needsBoot bool
}

func componentID(ci *compInfo, root string) string {
	rel, err := filepath.Rel(root, ci.dir)
	if err != nil || rel == "." {
		return ci.name
	}
	return filepath.ToSlash(rel) + "/" + ci.name
}

// liveCellElem returns T for a parameter of type *alias.Cell[T] where alias imports live.
func liveCellElem(typ string, imports map[string]string) (string, bool) {
	t := strings.TrimSpace(typ)
	if !strings.HasPrefix(t, "*") {
		return "", false
	}
	t = strings.TrimSpace(strings.TrimPrefix(t, "*"))
	dot := strings.IndexByte(t, '.')
	if dot <= 0 {
		return "", false
	}
	alias := t[:dot]
	if imports[alias] != liveImport {
		return "", false
	}
	rest := t[dot+1:]
	if !strings.HasPrefix(rest, "Cell[") || !strings.HasSuffix(rest, "]") {
		return "", false
	}
	elem := strings.TrimSpace(rest[len("Cell[") : len(rest)-1])
	if elem == "" {
		return "", false
	}
	return elem, true
}

// componentTag derives the custom element tag for a scripted component ID.
func componentTag(id string) string {
	var sb strings.Builder
	sb.WriteString("tc-")
	dash := true
	for _, r := range id {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			sb.WriteRune(r)
			dash = false
			continue
		}
		if !dash {
			sb.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(sb.String(), "-")
	if out == "tc-" {
		return "tc-component"
	}
	return out
}

func sanitizeID(id string) string {
	var sb strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		default:
			sb.WriteByte('_')
		}
	}
	return sb.String()
}

// prepareRun parses every .templ file once, takes over component resources,
// finds page roots from Go handlers, and prepares AST edits before Go emission.
func prepareRun(opts Options, files []string) (*prepared, map[string]Island, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, nil, err
	}
	module, err := modulePathAt(root)
	if err != nil {
		return nil, nil, err
	}
	p := &prepared{root: root, module: module, byComp: map[*compInfo]*clientComponent{}, pageByCi: map[*compInfo]*pageSpec{}, islandByCi: map[*compInfo]bool{}, clientDir: GenDir + "/components"}
	var tags = map[string]Island{}
	index := map[string]*compInfo{}
	var all []*compInfo

	for _, rel := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		isTemplatic := templcsyntax.IsTemplc(rel)
		src, err := os.ReadFile(abs)
		if err != nil {
			return nil, nil, err
		}
		tf, err := templcsyntax.Parse(rel, src)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", rel, err)
		}
		tf.Filepath = abs
		pf := &parsedFile{abs: abs, rel: rel, tf: tf, imports: templImports(tf), templatic: isTemplatic}
		u := &sourceUnit{pf: pf, templatic: isTemplatic, ciByNode: map[int]*compInfo{}}
		var specs map[int]Island
		if isTemplatic {
			specs, err = scanIslands(rel, tf)
			if err != nil {
				return nil, nil, err
			}
			for tag, spec := range specs {
				if prev, dup := tags[spec.Tag]; dup {
					return nil, nil, fmt.Errorf("island tag %q is used twice: %s (%s) and %s (%s)", spec.Tag, prev.File, prev.Component, rel, spec.Component)
				}
				tags[spec.Tag] = Island{Tag: spec.Tag, File: rel, Component: spec.Component}
				_ = tag
			}
		} else {
			specs = map[int]Island{}
			if err := rejectTemplaticSyntax(rel, tf); err != nil {
				return nil, nil, err
			}
		}
		u.islands = specs
		for i, node := range tf.Nodes {
			comp, ok := node.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			ci := &compInfo{comp: comp, file: pf, name: componentName(comp), dir: filepath.Dir(abs)}
			key := ci.dir + "\x00" + ci.name
			if prev, dup := index[key]; dup {
				return nil, nil, fmt.Errorf("%s: %s: component already declared in %s", rel, ci.name, prev.file.rel)
			}
			index[key] = ci
			u.ciByNode[i] = ci
			all = append(all, ci)
		}
		p.units = append(p.units, u)
	}

	// Non-pragma components own their script/style blocks and compose resources normally.
	islandByCi := p.islandByCi
	for i, ci := range all {
		_ = i
		u := unitOf(p, ci)
		if u == nil {
			continue
		}
		if !u.templatic {
			ci.kept = ci.comp.Children
			continue
		}
		if isIslandCi(u, ci) {
			islandByCi[ci] = true
			ci.kept = ci.comp.Children
			continue
		}
		keep, scripts, styles, err := takeComponentResources(ci.comp.Children)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %s: %w", ci.file.rel, ci.name, err)
		}
		ci.comp.Children = keep
		ci.kept = keep
		ci.ownScripts = scripts
		ci.ownStyles = styles
	}

	for _, ci := range all {
		ci.refs = compositionRefs(ci, index, root, module)
	}
	memo := map[*compInfo]bool{}
	for _, ci := range all {
		ci.hasMarkup = componentHasMarkup(ci, memo, map[*compInfo]bool{})
		if !ci.hasMarkup && !islandByCi[ci] {
			ci.comp.Children = nil
			ci.kept = nil
		}
	}
	p.comps = all

	// Find pages from Go handler calls.
	pageRoots, err := findPageComponents(root, module, p)
	if err != nil {
		return nil, nil, err
	}
	var templaticRoots []*compInfo
	for _, ci := range pageRoots {
		if ci.file.templatic {
			templaticRoots = append(templaticRoots, ci)
		}
	}
	pageRoots = templaticRoots
	for _, ci := range pageRoots {
		id := componentID(ci, root)
		ps := &pageSpec{ID: id, ci: ci, spec: Page{ID: id, Component: ci.name, File: ci.file.rel}}
		p.pages = append(p.pages, ps)
		p.pageByCi[ci] = ps
	}
	slices.SortFunc(p.pages, func(a, b *pageSpec) int { return strings.Compare(a.ID, b.ID) })

	// Build client modules for every non-pragma component with script/style.
	seenTags := map[string]*clientComponent{}
	for _, ci := range all {
		if islandByCi[ci] || !ci.hasMarkup {
			continue
		}
		if u := unitOf(p, ci); u == nil || !u.templatic {
			continue
		}
		scripts, styles := effectiveResources(ci)
		script := strings.Join(scripts, "\n\n")
		css := strings.Join(styles, "\n")
		hasScript := strings.TrimSpace(script) != ""
		if !hasScript && strings.TrimSpace(css) == "" {
			continue
		}
		id := componentID(ci, root)
		tag := ""
		if hasScript {
			tag = componentTag(id)
			if prev, dup := seenTags[tag]; dup {
				return nil, nil, fmt.Errorf("%s: %s: custom element tag %q is already used by %s (%s)", ci.file.rel, ci.name, tag, prev.File, prev.Component)
			}
			css = tag + " { display: contents; }\n" + css
		}
		cc := &clientComponent{
			ID:        id,
			Component: ci.name,
			Name:      sanitizeID(id),
			File:      ci.file.rel,
			Dir:       ci.dir,
			Script:    script,
			CSS:       css,
			Tag:       tag,
			HasScript: hasScript,
			HasStyle:  strings.TrimSpace(css) != "",
			Bindings:  nil,
		}
		if hasScript {
			seenTags[tag] = cc
		}
		sig, err := parseComponentSig(ci.comp.Expression.Value)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %s: %w", ci.file.rel, ci.name, err)
		}
		cc.Params = sig.params
		for _, param := range sig.params {
			if elem, ok := liveCellElem(param.typ, ci.file.imports); ok {
				cc.LiveParams = append(cc.LiveParams, liveClientParam{Name: param.name, ElemGoType: elem})
			}
		}
		if len(sig.params) == 1 {
			t := strings.TrimSpace(sig.params[0].typ)
			if isIdentType(t) {
				cc.PropsType = t
				cc.PropsParam = sig.params[0].name
			}
		}
		if cc.HasScript && len(cc.Params) > 0 {
			helper := "tcProps" + ci.name
			u := unitOf(p, ci)
			if u != nil {
				live := map[string]bool{}
				for _, lp := range cc.LiveParams {
					live[lp.Name] = true
				}
				u.extra = append(u.extra, propsHelperDecl(helper, id, cc.Params, live))
				cc.propsMarker = helper + "(" + paramNames(cc.Params) + ")"
				markClientRoot(ci, tag, cc.propsMarker)
			}
		} else if cc.HasScript {
			markClientRoot(ci, tag, "")
		}
		bindings, err := compileDirectives(ci, cc.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %s: %w", ci.file.rel, ci.name, err)
		}
		cc.Bindings = bindings
		gen := p.clientDir + "/" + cc.Name + ".ts"
		cc.ScriptFile = gen
		if cc.HasStyle {
			cc.StyleFile = p.clientDir + "/" + cc.Name + ".css"
		}
		if cc.PropsType != "" {
			cc.TypesFile = p.clientDir + "/" + cc.Name + ".types.ts"
		}
		p.client = append(p.client, cc)
		p.byComp[ci] = cc
	}
	slices.SortFunc(p.client, func(a, b *clientComponent) int { return strings.Compare(a.ID, b.ID) })

	// Mark the page context after component roots are wrapped so the GoCode stays
	// at the top of the page component even when the page itself has a script.
	for _, ps := range p.pages {
		ci := ps.ci
		u := unitOf(p, ci)
		if u == nil {
			continue
		}
		helper := "tcPage" + ci.name
		u.extra = append(u.extra, fmt.Sprintf("func %s(ctx context.Context) context.Context { return templatic.UsePage(ctx, %q) }", helper, ps.ID))
		ci.comp.Children = append([]parser.Node{&parser.GoCode{Expression: parser.Expression{Value: "ctx = " + helper + "(ctx)"}}}, ci.comp.Children...)
	}

	// Resolve the component modules each page needs through composition.
	for _, ps := range p.pages {
		seen := map[*compInfo]bool{}
		var ids []string
		needsBoot := false
		var walk func(*compInfo)
		walk = func(ci *compInfo) {
			if ci == nil || seen[ci] {
				return
			}
			seen[ci] = true
			if p.islandByCi[ci] {
				needsBoot = true
			}
			if cc := p.byComp[ci]; cc != nil {
				ids = append(ids, cc.ID)
			}
			if componentNeedsBoot(ci) {
				needsBoot = true
			}
			if cc := p.byComp[ci]; cc != nil && len(cc.LiveParams) > 0 {
				needsBoot = true
			}
			for _, ref := range ci.refs {
				walk(ref)
			}
		}
		walk(ps.ci)
		ps.comps = ids
		ps.needsBoot = needsBoot
		ps.spec.Components = append([]string(nil), ids...)
		ps.file = GenDir + "/pages/" + ps.ID + ".ts"
	}
	return p, tags, nil
}

func isIdentType(t string) bool {
	if t == "" {
		return false
	}
	for i, r := range t {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func unitOf(p *prepared, ci *compInfo) *sourceUnit {
	for _, u := range p.units {
		if u.pf == ci.file {
			return u
		}
	}
	return nil
}

func isIslandCi(u *sourceUnit, ci *compInfo) bool {
	for idx, c := range u.ciByNode {
		if c == ci {
			_, ok := u.islands[idx]
			return ok
		}
	}
	return false
}

func propsHelperDecl(helper, id string, params []goParam, live map[string]bool) string {
	var decl, args []string
	for _, p := range params {
		decl = append(decl, p.name+" "+p.typ)
		args = append(args, p.name)
	}
	value := "nil"
	if len(live) > 0 {
		var fields []string
		for _, p := range params {
			expr := p.name
			if live[p.name] {
				expr += ".Get()"
			}
			fields = append(fields, fmt.Sprintf("%q: %s", p.name, expr))
		}
		value = "map[string]any{" + strings.Join(fields, ", ") + "}"
	} else {
		switch len(params) {
		case 1:
			value = params[0].name
		case 0:
		default:
			var fields []string
			for _, p := range params {
				fields = append(fields, fmt.Sprintf("%q: %s", p.name, p.name))
			}
			value = "map[string]any{" + strings.Join(fields, ", ") + "}"
		}
	}
	call := fmt.Sprintf("templatic.ComponentProps(%q, %s", id, value)
	if len(live) > 0 {
		var entries []string
		for _, p := range params {
			if live[p.name] {
				entries = append(entries, fmt.Sprintf("%q: %s.Name()", p.name, p.name))
			}
		}
		call += ", map[string]string{" + strings.Join(entries, ", ") + "}"
	}
	call += ")"
	_ = args
	return fmt.Sprintf("func %s(%s) templ.Component { return %s }", helper, strings.Join(decl, ", "), call)
}

func paramNames(params []goParam) string {
	out := make([]string, 0, len(params))
	for _, p := range params {
		out = append(out, p.name)
	}
	return strings.Join(out, ", ")
}

// markClientRoot wraps a scripted component in its custom element host and puts
// the props marker as its first child; the browser upgrades the host when the
// component module defines the tag.
func markClientRoot(ci *compInfo, tag, propsCall string) {
	children := make([]parser.Node, 0, len(ci.kept)+1)
	if propsCall != "" {
		children = append(children, &parser.TemplElementExpression{Expression: parser.Expression{Value: propsCall}})
	}
	children = append(children, ci.kept...)
	host := &parser.Element{Name: tag, Children: children}
	ci.comp.Children = []parser.Node{host}
	ci.kept = []parser.Node{host}
}

// --- page discovery from the app's Go handlers ---

type goFileInfo struct {
	path    string
	dir     string
	file    *ast.File
	imports map[string]string
}

type funcInfo struct {
	decl *ast.FuncDecl
	file *goFileInfo
}

func findPageComponents(root, module string, p *prepared) ([]*compInfo, error) {
	index := map[string]*compInfo{}
	for _, ci := range p.comps {
		index[ci.dir+"\x00"+ci.name] = ci
	}
	fset := token.NewFileSet()
	var files []*goFileInfo
	funcs := map[string]*funcInfo{}
	var dirs []string
	seenDir := map[string]bool{}
	err := filepath.WalkDir(root, func(fp string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDir(d.Name()) && fp != root {
				return filepath.SkipDir
			}
			if !seenDir[fp] {
				seenDir[fp] = true
				dirs = append(dirs, fp)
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
		im := map[string]string{}
		for _, is := range f.Imports {
			ip, err := strconv.Unquote(is.Path.Value)
			if err != nil {
				continue
			}
			alias := path.Base(ip)
			if is.Name != nil {
				alias = is.Name.Name
			}
			if alias == "_" || alias == "." {
				continue
			}
			if d, ok := resolveImportDir(root, module, ip); ok {
				if name := packageNameIn(d); name != "" {
					alias = name
				}
			}
			im[alias] = ip
		}
		gi := &goFileInfo{path: fp, dir: filepath.Dir(fp), file: f, imports: im}
		files = append(files, gi)
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil {
				continue
			}
			funcs[gi.dir+"\x00"+fd.Name.Name] = &funcInfo{decl: fd, file: gi}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = dirs

	var roots []*compInfo
	seen := map[*compInfo]bool{}
	add := func(ci *compInfo) {
		if ci != nil && !seen[ci] {
			seen[ci] = true
			roots = append(roots, ci)
		}
	}
	resolveCompCall := func(fun ast.Expr, gi *goFileInfo) *compInfo {
		switch x := fun.(type) {
		case *ast.Ident:
			return index[gi.dir+"\x00"+x.Name]
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if !ok {
				return nil
			}
			ip, ok := gi.imports[id.Name]
			if !ok {
				return nil
			}
			dir, ok := resolveImportDir(root, module, ip)
			if !ok {
				return nil
			}
			return index[dir+"\x00"+x.Sel.Name]
		}
		return nil
	}
	resolveFunc := func(fun ast.Expr, gi *goFileInfo) *funcInfo {
		switch x := fun.(type) {
		case *ast.Ident:
			return funcs[gi.dir+"\x00"+x.Name]
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if !ok {
				return nil
			}
			ip, ok := gi.imports[id.Name]
			if !ok {
				return nil
			}
			dir, ok := resolveImportDir(root, module, ip)
			if !ok {
				return nil
			}
			return funcs[dir+"\x00"+x.Sel.Name]
		}
		return nil
	}
	visitedFuncs := map[*funcInfo]bool{}
	var visitBody func(*ast.BlockStmt, *goFileInfo, map[*compInfo]bool)
	var visitExpr func(ast.Expr, *goFileInfo, map[*compInfo]bool)
	visitExpr = func(e ast.Expr, gi *goFileInfo, local map[*compInfo]bool) {
		switch x := e.(type) {
		case *ast.CallExpr:
			if ci := resolveCompCall(x.Fun, gi); ci != nil {
				local[ci] = true
				return
			}
			if fn := resolveFunc(x.Fun, gi); fn != nil && !visitedFuncs[fn] {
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
				return resolveCompCall(x.Fun, gi)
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
			if sel.Sel.Name != "Handler" && sel.Sel.Name != "ComponentHandler" {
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
		imp := map[string]string{}
		for alias, ip := range u.pf.imports {
			importDir, ok := resolveImportDir(root, module, ip)
			name := alias
			if ok {
				if n := packageNameIn(importDir); n != "" {
					name = n
				}
			}
			imp[name] = ip
		}
		for _, node := range u.pf.tf.Nodes {
			expr, ok := node.(*parser.TemplateFileGoExpression)
			if !ok {
				continue
			}
			f, err := goparser.ParseFile(fset, u.pf.abs, "package p\n"+expr.Expression.Value, 0)
			if err != nil {
				continue
			}
			scanFile(&goFileInfo{path: u.pf.abs, dir: dir, file: f, imports: imp})
		}
	}
	slices.SortFunc(roots, func(a, b *compInfo) int { return strings.Compare(componentID(a, root), componentID(b, root)) })
	return roots, nil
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

// fillLiveParamTSTypes resolves the TypeScript type of each live cell param
// from the generated Go function signature.
func fillLiveParamTSTypes(prog *program, cc *clientComponent) error {
	if len(cc.LiveParams) == 0 {
		return nil
	}
	pkg := prog.pkgInDir(cc.Dir)
	if pkg == nil || pkg.Types == nil {
		return fmt.Errorf("generate: live component %s: package not loaded", cc.Component)
	}
	obj := pkg.Types.Scope().Lookup(cc.Component)
	fn, ok := obj.(*types.Func)
	if !ok {
		return fmt.Errorf("generate: live component %s not found in %s", cc.Component, cc.File)
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return fmt.Errorf("generate: live component %s has no signature", cc.Component)
	}
	byName := map[string]*liveClientParam{}
	for i := range cc.LiveParams {
		byName[cc.LiveParams[i].Name] = &cc.LiveParams[i]
	}
	for i := 0; i < sig.Params().Len(); i++ {
		param := sig.Params().At(i)
		lp := byName[param.Name()]
		if lp == nil {
			continue
		}
		ptr, ok := types.Unalias(param.Type()).(*types.Pointer)
		if !ok {
			return fmt.Errorf("generate: live component %s: parameter %s is not a cell pointer", cc.Component, param.Name())
		}
		named, ok := types.Unalias(ptr.Elem()).(*types.Named)
		if !ok || named.TypeArgs().Len() != 1 {
			return fmt.Errorf("generate: live component %s: parameter %s is not a live.Cell[T]", cc.Component, param.Name())
		}
		conv := &tsConv{
			out:   &propsTypes{Interfaces: map[string]string{}, Fields: map[string][]string{}},
			names: map[string]string{},
			used:  map[string]bool{},
		}
		lp.TSType = conv.tsType(named.TypeArgs().At(0))
		if len(conv.errs) > 0 {
			return fmt.Errorf("generate: live component %s: parameter %s: %s", cc.Component, param.Name(), strings.Join(conv.errs, "; "))
		}
		if len(conv.out.Interfaces) > 0 {
			return fmt.Errorf("generate: live component %s: parameter %s: struct cell values are not supported yet", cc.Component, param.Name())
		}
	}
	return nil
}

// componentNeedsBoot reports whether a page uses runtime features beyond mounting component scripts.
func componentNeedsBoot(ci *compInfo) bool {
	var found bool
	expr := func(v string) {
		for _, needle := range []string{"ui.Hook", "ui.Button", "ui.Link", "ui.FormFor", "ui.Cell", "ui.SessionCell", "live.", "Live:", "Modules:", "Preload:", "ui.Dialog", "ui.PostTo"} {
			if strings.Contains(v, needle) {
				found = true
				return
			}
		}
	}
	walkNodes(ci.kept, func(n parser.Node) {
		switch x := n.(type) {
		case *parser.CallTemplateExpression:
			expr(x.Expression.Value)
		case *parser.TemplElementExpression:
			expr(x.Expression.Value)
		case *parser.GoCode:
			expr(x.Expression.Value)
		case *parser.RawElement:
			expr(x.Contents)
		case *parser.Text:
			expr(x.Value)
		}
	})
	return found
}

// rejectTemplaticSyntax keeps plain .templ files plain: templatic pragmas and
// directives must live in .templc files.
func rejectTemplaticSyntax(rel string, tf *parser.TemplateFile) error {
	if islandPragma.MatchString(templateText(tf)) {
		return fmt.Errorf("%s: templatic pragmas belong in .templc files", rel)
	}
	var bad string
	var walk func([]parser.Node)
	walk = func(nodes []parser.Node) {
		for _, n := range nodes {
			if bad != "" {
				return
			}
			if el, ok := n.(*parser.Element); ok {
				for _, a := range el.Attributes {
					if ca, ok := a.(*parser.ConstantAttribute); ok {
						k := ca.Key.String()
						if strings.HasPrefix(k, "bind:") || strings.HasPrefix(k, "on:") {
							bad = k
							return
						}
					}
				}
				walk(el.Children)
				continue
			}
			if c, ok := n.(parser.CompositeNode); ok {
				walk(c.ChildNodes())
			}
		}
	}
	for _, n := range tf.Nodes {
		if comp, ok := n.(*parser.HTMLTemplate); ok {
			walk(comp.Children)
		}
	}
	if bad != "" {
		return fmt.Errorf("%s: templatic directive %q belongs in a .templc file", rel, bad)
	}
	return nil
}

func templateText(tf *parser.TemplateFile) string {
	var b bytes.Buffer
	_ = tf.Write(&b)
	return b.String()
}
