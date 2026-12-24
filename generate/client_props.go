package generate

import (
	"fmt"
	"go/ast"
	"go/types"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"golang.org/x/tools/go/types/typeutil"
)

const clientPropsType = "ClientProps"

type propsProjection struct {
	element *parser.Element
	attr    *parser.ExpressionAttribute
}

func (p *propsProjection) marker(id string) string {
	return "templruntime.ClientProps(" + strconv.Quote(id) + ", (" + p.attr.Expression.Value + "))"
}

func projectedPropsTypes(prog *program, cc *clientComponent) (*propsTypes, error) {
	pkg := prog.pkgInDir(cc.Dir)
	if pkg == nil || pkg.TypesInfo == nil {
		return nil, fmt.Errorf("client:props: component package is not loaded")
	}
	if err := pkgErr(pkg); err != nil {
		return nil, err
	}
	var projected types.Type
	for _, f := range pkg.Syntax {
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Name.Name != cc.Component || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					return true
				}
				fn := typeutil.StaticCallee(pkg.TypesInfo, call)
				if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == templaticImport+"/templc/runtime" && fn.Name() == "ClientProps" {
					projected = pkg.TypesInfo.TypeOf(call.Args[1])
				}
				return true
			})
		}
	}
	if projected == nil {
		return nil, fmt.Errorf("client:props: could not resolve the declared value")
	}
	t := types.Unalias(projected)
	root, _ := t.(*types.Named)
	st, ok := t.Underlying().(*types.Struct)
	if !ok || hasMarshaler(t) {
		return nil, fmt.Errorf("client:props requires a Go struct with a JSON field shape, got %s", projected)
	}
	ts, err := convertStructShape(root, st, clientPropsType, true)
	if err != nil {
		return nil, fmt.Errorf("client:props: %w", err)
	}
	if len(ts.Warnings) > 0 {
		return nil, fmt.Errorf("client:props: cannot derive JSON types for %s", strings.Join(ts.Warnings, "; "))
	}
	return ts, nil
}
