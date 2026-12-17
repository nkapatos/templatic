package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	goparser "go/parser"
	"go/token"
	"strconv"
)

// rewriteTemplcImports points generated .templc Go at templatic's templc
// façade instead of importing templ directly.
func rewriteTemplcImports(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := goparser.ParseFile(fset, "", src, goparser.ParseComments)
	if err != nil {
		return nil, err
	}
	changed := false
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		switch p {
		case "github.com/a-h/templ":
			imp.Path.Value = strconv.Quote("github.com/nkapatos/templatic/templc")
			if imp.Name == nil {
				imp.Name = ast.NewIdent("templ")
			}
			changed = true
		case "github.com/a-h/templ/runtime":
			imp.Path.Value = strconv.Quote("github.com/nkapatos/templatic/templc/runtime")
			changed = true
		}
	}
	if !changed {
		return src, nil
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, err
	}
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("generated Go after templc import rewrite: %w", err)
	}
	return out, nil
}
