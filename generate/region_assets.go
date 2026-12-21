package generate

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/types/typeutil"
)

// Keep the receiver: two instances of the same struct can serve different pages.
type regionSlot struct {
	base  types.Object
	field *types.Var
}

func regionLocation(info *types.Info, expr ast.Expr) regionSlot {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return regionSlot{base: info.ObjectOf(x)}
	case *ast.SelectorExpr:
		if sel := info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal {
			if id, ok := ast.Unparen(x.X).(*ast.Ident); ok {
				return regionSlot{base: info.ObjectOf(id), field: sel.Obj().(*types.Var)}
			}
		} else {
			return regionSlot{base: info.ObjectOf(x.Sel)}
		}
	}
	return regionSlot{}
}

type regionSource struct {
	info *types.Info
	expr ast.Expr
}

type regionGraph struct {
	components map[*types.Func]*compInfo
	bodies     map[*types.Func]*ast.BlockStmt
	infos      map[*types.Package]*types.Info
	values     map[regionSlot][]regionSource
}

// liveAssets identifies components that render live state and follows page regions
// to their callbacks. Reading a Go snapshot alone needs no browser runtime.
func (p *prepared) liveAssets(prog *program) map[*compInfo][]*compInfo {
	g := regionGraph{
		components: map[*types.Func]*compInfo{}, bodies: map[*types.Func]*ast.BlockStmt{},
		infos: map[*types.Package]*types.Info{}, values: map[regionSlot][]regionSource{},
	}
	for _, ci := range p.comps {
		if pkg := prog.pkgInDir(ci.dir); pkg != nil && pkg.Types != nil {
			if fn, ok := pkg.Types.Scope().Lookup(ci.name).(*types.Func); ok {
				g.components[fn] = ci
			}
		}
	}
	pages := map[*compInfo]bool{}
	for _, ps := range p.pages {
		pages[ps.ci] = true
	}
	for _, pkg := range prog.pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		g.infos[pkg.Types] = pkg.TypesInfo
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
					if fn, ok := pkg.TypesInfo.Defs[fd.Name].(*types.Func); ok {
						g.bodies[fn] = fd.Body
					}
				}
			}
		}
	}
	out := map[*compInfo][]*compInfo{}
	uses := map[*compInfo][]regionSlot{}
	for fn, ci := range g.components {
		if g.bodies[fn] == nil {
			continue
		}
		info := g.infos[fn.Pkg()]
		ast.Inspect(g.bodies[fn], func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Render" && sel.Sel.Name != "With" && sel.Sel.Name != "Attr") {
				return true
			}
			method := typeutil.StaticCallee(info, call)
			if method == nil || method.Pkg() == nil || method.Pkg().Path() != liveImport || method.Signature().Recv() == nil {
				return true
			}
			out[ci] = nil
			if pages[ci] && isRegion(info.TypeOf(sel.X)) {
				uses[ci] = append(uses[ci], regionLocation(info, sel.X))
			}
			return true
		})
	}
	if len(uses) == 0 {
		return out
	}
	for _, pkg := range prog.pkgs {
		if pkg.TypesInfo != nil {
			for _, file := range pkg.Syntax {
				g.indexValues(pkg.TypesInfo, file, uses)
			}
		}
	}
	for page, slots := range uses {
		seen := map[regionSlot]bool{}
		for _, slot := range slots {
			out[page] = append(out[page], g.resolve(slot, seen)...)
		}
	}
	return out
}

func (g *regionGraph) indexValues(info *types.Info, file *ast.File, uses map[*compInfo][]regionSlot) {
	assign := func(lhs, rhs ast.Expr) {
		if isRegion(info.TypeOf(rhs)) {
			slot := regionLocation(info, lhs)
			g.values[slot] = append(g.values[slot], regionSource{info, rhs})
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					assign(lhs, x.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			if len(x.Names) == len(x.Values) {
				for i, name := range x.Names {
					assign(name, x.Values[i])
				}
			}
		case *ast.CallExpr:
			fn := typeutil.StaticCallee(info, x)
			if len(uses[g.components[fn]]) == 0 {
				return true
			}
			params := fn.Signature().Params()
			for i, arg := range x.Args {
				if i < params.Len() {
					slot := regionSlot{base: params.At(i)}
					g.values[slot] = append(g.values[slot], regionSource{info, arg})
				}
			}
		}
		return true
	})
}

func (g *regionGraph) resolve(slot regionSlot, seen map[regionSlot]bool) (refs []*compInfo) {
	if slot.base == nil || seen[slot] {
		return nil
	}
	seen[slot] = true
	if slot.field != nil {
		for _, src := range g.values[regionSlot{base: slot.base}] {
			base := regionLocation(src.info, src.expr)
			refs = append(refs, g.resolve(regionSlot{base: base.base, field: slot.field}, seen)...)
		}
	}
	for _, src := range g.values[slot] {
		call, ok := ast.Unparen(src.expr).(*ast.CallExpr)
		if !ok {
			refs = append(refs, g.resolve(regionLocation(src.info, src.expr), seen)...)
			continue
		}
		fn := typeutil.StaticCallee(src.info, call)
		if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == liveImport && fn.Name() == "Region" && len(call.Args) == 2 {
			refs = append(refs, g.renderer(src.info, ast.Unparen(call.Args[1]))...)
		}
	}
	return refs
}

func (g *regionGraph) renderer(info *types.Info, callback ast.Expr) (refs []*compInfo) {
	var body *ast.BlockStmt
	if lit, ok := callback.(*ast.FuncLit); ok {
		body = lit.Body
	} else if fn, ok := regionLocation(info, callback).base.(*types.Func); ok {
		if ci := g.components[fn]; ci != nil {
			return []*compInfo{ci}
		}
		body, info = g.bodies[fn], g.infos[fn.Pkg()]
	}
	if body == nil {
		return nil
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if ci := g.components[typeutil.StaticCallee(info, call)]; ci != nil {
				refs = append(refs, ci)
			}
		}
		return true
	})
	return refs
}

func isRegion(t types.Type) bool {
	if t == nil {
		return false
	}
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == liveImport && named.Obj().Name() == "Region"
}
