package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/types"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/nkapatos/templatic/internal/markup"
)

// Use a name that cannot match a function literal from the original template.
func attributeProbePrefix(src []byte) string {
	prefix := []byte("_templaticAttribute")
	for bytes.Contains(src, prefix) {
		prefix = append(prefix, '_')
	}
	return string(prefix)
}

type typedAttrCandidate struct {
	slot        *parser.Attribute
	original    *parser.ExpressionAttribute
	expr        string
	element     *parser.Element
	conditional bool
}

func typedAttrCandidates(tf *parser.TemplateFile) []typedAttrCandidate {
	var candidates []typedAttrCandidate
	var attrs func(el *parser.Element, list []parser.Attribute, conditional bool)
	attrs = func(el *parser.Element, list []parser.Attribute, conditional bool) {
		for i, attr := range list {
			switch a := attr.(type) {
			case *parser.ConditionalAttribute:
				attrs(el, a.Then, true)
				attrs(el, a.Else, true)
			case *parser.ExpressionAttribute:
				if _, ok := a.Key.(parser.ConstantAttributeKey); !ok {
					continue
				}
				if expr, ok := singleAttrArg(a.Expression.Value); ok {
					candidates = append(candidates, typedAttrCandidate{&list[i], a, expr, el, conditional})
				}
			}
		}
	}
	var walk func([]parser.Node)
	walk = func(nodes []parser.Node) {
		for _, n := range nodes {
			switch el := n.(type) {
			case *parser.Element:
				attrs(el, el.Attributes, false)
			case *parser.RawElement:
				attrs(nil, el.Attributes, false)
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
	return candidates
}

// A class attribute can contain a list of Go expressions, not just one value.
func singleAttrArg(src string) (string, bool) {
	const prefix = "f("
	e, err := goparser.ParseExpr(prefix + src + ")")
	if err != nil {
		return "", false
	}
	c, ok := e.(*ast.CallExpr)
	if !ok || len(c.Args) != 1 || c.Ellipsis.IsValid() {
		return "", false
	}
	arg := c.Args[0]
	if _, literal := ast.Unparen(arg).(*ast.BasicLit); literal {
		return "", false
	}
	return src[int(arg.Pos())-1-len(prefix) : int(arg.End())-1-len(prefix)], true
}

func (c typedAttrCandidate) spread(value string) *parser.SpreadAttributes {
	expr := c.original.Expression
	expr.Value = value
	return &parser.SpreadAttributes{Expression: expr, Range: c.original.Range}
}

// Probe in templ's actual Go scope without imposing its ordinary attribute value
// type. The probes exist only in the go/packages overlay, never in the output.
func emitAttrProbes(tf *parser.TemplateFile, rel, prefix string, candidates []typedAttrCandidate) ([]byte, error) {
	for i, c := range candidates {
		*c.slot = c.spread(fmt.Sprintf("func(%s%d ...interface{}) templ.Attributes { return nil }(%s)", prefix, i, c.expr))
	}
	defer func() {
		for _, c := range candidates {
			*c.slot = c.original
		}
	}()
	return renderTemplateGo(tf, rel, true)
}

func (c typedAttrCandidate) lowerCell(rel string) error {
	key := c.original.Key.String()
	if !markup.ValidCellAttribute(key) {
		pos := c.original.Range.From
		return fmt.Errorf("%s:%d:%d: a live cell cannot bind %q; use class, value, data-* or aria-*, or read a snapshot with Get()", rel, pos.Line+1, pos.Col+1, key)
	}
	*c.slot = c.spread("(" + c.expr + ").Attr(" + strconv.Quote(key) + ")")
	return nil
}

func probeIndex(call *ast.CallExpr, prefix string) (int, bool) {
	fn, ok := call.Fun.(*ast.FuncLit)
	if !ok || len(call.Args) != 1 || len(fn.Type.Params.List) != 1 {
		return 0, false
	}
	param := fn.Type.Params.List[0]
	if len(param.Names) != 1 {
		return 0, false
	}
	suffix, ok := strings.CutPrefix(param.Names[0].Name, prefix)
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(suffix)
	return i, err == nil && i >= 0
}

func isLiveCellPointer(t types.Type) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == liveImport && obj.Name() == "Cell"
}

type typedAttrFile struct {
	unit       *sourceUnit
	candidates []typedAttrCandidate
}

func lowerTypedAttributes(root string, files map[string]typedAttrFile, overlay map[string][]byte) error {
	if len(files) == 0 {
		return nil
	}
	p, err := loadAppPackages(root, overlay)
	if err != nil {
		return err
	}
	for _, pkg := range p.pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, syntax := range pkg.Syntax {
			f, ok := files[p.fset.PositionFor(syntax.Pos(), false).Filename]
			if !ok {
				continue
			}
			var diagnostic error
			ast.Inspect(syntax, func(n ast.Node) bool {
				if diagnostic != nil {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				i, ok := probeIndex(call, f.unit.attrProbePrefix)
				if !ok || i >= len(f.candidates) {
					return true
				}
				t := pkg.TypesInfo.TypeOf(call.Args[0])
				switch {
				case isLiveCellPointer(t):
					diagnostic = f.candidates[i].lowerCell(f.unit.pf.rel)
				case isFormAction(t):
					diagnostic = f.candidates[i].lowerFormAction(f.unit.pf.rel)
				}
				return diagnostic == nil
			})
			if diagnostic != nil {
				return diagnostic
			}
		}
	}
	return nil
}
