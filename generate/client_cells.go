package generate

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"golang.org/x/tools/go/types/typeutil"
)

type cellBinding struct {
	name    string
	element *parser.Element
	attr    *parser.ExpressionAttribute
	tsType  string
}

func (b cellBinding) marker() parser.Node {
	return &parser.TemplElementExpression{Expression: parser.Expression{
		Value: "templruntime.ClientCell(" + strconv.Quote(b.name) + ", (" + b.attr.Expression.Value + "))",
	}}
}

func resolveClientCells(prog *program, cc *clientComponent) error {
	pkg := prog.pkgInDir(cc.Dir)
	if pkg == nil || pkg.TypesInfo == nil {
		return fmt.Errorf("client:cell: component package is not loaded")
	}
	if err := pkgErr(pkg); err != nil {
		return fmt.Errorf("client:cell: %w", err)
	}
	args := map[string]types.Type{}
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
				if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == templaticImport+"/templc/runtime" && fn.Name() == "ClientCell" {
					name := pkg.TypesInfo.Types[call.Args[0]].Value
					if name != nil && name.Kind() == constant.String {
						args[constant.StringVal(name)] = pkg.TypesInfo.TypeOf(call.Args[1])
					}
				}
				return true
			})
		}
	}
	conv := &tsConv{
		out:   &propsTypes{Interfaces: map[string]string{}, Fields: map[string][]string{}},
		names: map[string]string{}, used: map[string]bool{}, strict: true,
	}
	for i := range cc.cells {
		conv.used[fmt.Sprintf("Value%d", i)] = true
	}
	for i := range cc.cells {
		binding := &cc.cells[i]
		t := args[binding.name]
		if t == nil || !isLiveCellPointer(t) {
			return fmt.Errorf("client:cell:%s requires a *live.Cell[T]", binding.name)
		}
		ptr := types.Unalias(t).(*types.Pointer)
		cell := types.Unalias(ptr.Elem()).(*types.Named)
		conv.field = binding.name
		binding.tsType = conv.tsType(cell.TypeArgs().At(0))
		if problems := append(conv.errs, conv.out.Warnings...); len(problems) > 0 {
			return fmt.Errorf("client:cell:%s: %s", binding.name, strings.Join(problems, "; "))
		}
	}
	// Keep generated cell shape names separate from the author's imports and props.
	if len(conv.out.Interfaces) > 0 {
		var ts strings.Builder
		ts.WriteString("namespace __CellTypes {\n")
		for _, name := range slices.Sorted(maps.Keys(conv.out.Interfaces)) {
			fmt.Fprintf(&ts, "  export interface %s {\n%s  }\n", name, conv.out.Interfaces[name])
		}
		for i := range cc.cells {
			alias := fmt.Sprintf("Value%d", i)
			fmt.Fprintf(&ts, "  export type %s = %s;\n", alias, cc.cells[i].tsType)
			cc.cells[i].tsType = "__CellTypes." + alias
		}
		ts.WriteString("}\n\n")
		cc.cellTypes = ts.String()
	}
	return nil
}
