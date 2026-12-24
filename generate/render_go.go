package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	goparser "go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
)

// renderPrepared resolves typed attributes in a temporary overlay before emitting Go.
func renderPrepared(opts Options, p *prepared, s *Summary, pending *[]unresolvedQuals) error {
	files := map[string]typedAttrFile{}
	overlay := map[string][]byte{}
	for _, u := range p.units {
		rel := u.pf.rel
		tf := u.pf.tf.TemplateFile
		goPath := templateGoPath(u.pf.abs)
		var candidates []typedAttrCandidate
		if u.templatic {
			candidates = typedAttrCandidates(tf)
		}
		var formatted []byte
		var err error
		if len(candidates) != 0 {
			formatted, err = emitAttrProbes(tf, rel, u.attrProbePrefix, candidates)
			files[goPath] = typedAttrFile{unit: u, candidates: candidates}
			overlay[goPath] = formatted
		} else {
			formatted, err = renderTemplateGo(tf, rel, u.templatic)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if len(candidates) == 0 {
			if err := writeAtomic(goPath, formatted); err != nil {
				return err
			}
		}
		s.Emitted = append(s.Emitted, templateGoPath(rel))
		if !u.templatic {
			continue
		}

		genPath := strings.TrimSuffix(u.pf.abs, ".templc") + "_tc.go"
		wrote, unresolved, err := writeGenGo(genPath, formatted, u.extra)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if len(unresolved) > 0 {
			*pending = append(*pending, unresolvedQuals{rel: rel, genPath: genPath, names: unresolved})
		}
		if wrote {
			genBytes, err := os.ReadFile(genPath)
			if err != nil {
				return err
			}
			genBytes, err = rewriteTemplcImports(genBytes)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			if err := writeAtomic(genPath, genBytes); err != nil {
				return err
			}
			s.Emitted = append(s.Emitted, strings.TrimSuffix(rel, ".templc")+"_tc.go")
		}
	}
	if err := lowerTypedAttributes(opts.Root, files, overlay); err != nil {
		return err
	}
	for _, u := range p.units {
		goPath := templateGoPath(u.pf.abs)
		if _, ok := files[goPath]; !ok {
			continue
		}
		formatted, err := renderTemplateGo(u.pf.tf.TemplateFile, u.pf.rel, u.templatic)
		if err != nil {
			return fmt.Errorf("%s: %w", u.pf.rel, err)
		}
		if err := writeAtomic(goPath, formatted); err != nil {
			return err
		}
	}
	return nil
}

func pruneUnusedTemplaticImport(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := goparser.ParseFile(fset, "", src, goparser.ParseComments)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	changed := false
	var decls []ast.Decl
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			decls = append(decls, d)
			continue
		}
		var specs []ast.Spec
		for _, sp := range gd.Specs {
			is, ok := sp.(*ast.ImportSpec)
			if !ok {
				specs = append(specs, sp)
				continue
			}
			p, err := strconv.Unquote(is.Path.Value)
			if err != nil || p != templaticImport {
				specs = append(specs, sp)
				continue
			}
			local := pkgNameForImport(p)
			if is.Name != nil {
				local = is.Name.Name
			}
			if local == "_" || local == "." || used[local] {
				specs = append(specs, sp)
				continue
			}
			changed = true
		}
		gd.Specs = specs
		if len(specs) > 0 {
			decls = append(decls, gd)
		}
	}
	if !changed {
		return src, nil
	}
	f.Decls = decls
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, err
	}
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, err
	}
	return out, nil
}

func pkgNameForImport(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
