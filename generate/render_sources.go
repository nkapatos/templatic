package generate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// renderPrepared emits the Go output and glue for files prepared by prepareRun.
func renderPrepared(opts Options, p *prepared, tags map[string]Island, s *Summary, pending *[]unresolvedQuals) error {
	_ = tags
	for _, u := range p.units {
		rel := u.pf.rel
		tf := u.pf.tf
		abs := u.pf.abs

		if !u.templatic {
			formatted, err := emitGo(tf, filepath.ToSlash(rel))
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			formatted = rewriteTemplImports(formatted)
			formatted, err = pruneUnusedTemplaticImport(formatted)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			goPath := strings.TrimSuffix(abs, ".templ") + "_templ.go"
			if err := writeAtomic(goPath, formatted); err != nil {
				return err
			}
			s.Emitted = append(s.Emitted, strings.TrimSuffix(rel, ".templ")+"_templ.go")
			continue
		}

		var islands []Island
		for i, node := range tf.Nodes {
			comp, ok := node.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			if spec, is := u.islands[i]; is {
				extracted, err := takeover(comp)
				if err != nil {
					return fmt.Errorf("%s: %s: %w", rel, spec.Component, err)
				}
				spec.Script = extracted.script
				spec.CSS = extracted.css
				spec.FileDir = filepath.ToSlash(filepath.Dir(rel))
				u.islands[i] = spec
				islands = append(islands, spec)
			}
		}

		formatted, err := emitGo(tf, filepath.ToSlash(rel))
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		formatted, err = pruneUnusedTemplaticImport(formatted)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		formatted, err = rewriteTemplcImports(formatted)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		goPath := strings.TrimSuffix(abs, ".templc") + "_templc.go"
		if err := writeAtomic(goPath, formatted); err != nil {
			return err
		}
		s.Emitted = append(s.Emitted, strings.TrimSuffix(rel, ".templc")+"_templc.go")

		var decls []string
		decls = append(decls, u.extra...)
		for i, node := range tf.Nodes {
			comp, ok := node.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			spec, isIsland := u.islands[i]
			if !isIsland {
				continue
			}
			sig, err := parseComponentSig(comp.Expression.Value)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", rel, componentName(comp), err)
			}
			d, err := islandConstructor(spec, sig)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			decls = append(decls, d)
		}
		genPath := strings.TrimSuffix(abs, ".templc") + "_tc.go"
		wrote, unresolved, err := writeGenGo(genPath, formatted, decls)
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
		s.Islands = append(s.Islands, islands...)
	}
	return nil
}

// writeClientAssets writes generated component modules, their CSS/types and page entries.
func writeClientAssets(opts Options, p *prepared, prog *program) error {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return err
	}
	compDir := filepath.Join(root, GenDir, "components")
	if err := resetDir(compDir); err != nil {
		return err
	}
	pagesDir := filepath.Join(root, GenDir, "pages")
	if err := resetDir(pagesDir); err != nil {
		return err
	}

	// Component modules.
	for _, cc := range p.client {
		genTS := filepath.Join(root, filepath.FromSlash(cc.ScriptFile))
		genDir := filepath.Dir(genTS)
		script := rebaseSourceRelative(cc.Script, genDir, cc.Dir, jsRelImport)
		css := rebaseSourceRelative(cc.CSS, genDir, cc.Dir, cssRelImport)
		if cc.HasStyle {
			if err := writeGenerated(filepath.Join(root, filepath.FromSlash(cc.StyleFile)), css); err != nil {
				return err
			}
		}
		if cc.TypesFile != "" {
			relDir := relDirSlash(root, cc.Dir)
			types, err := convertPropsTypes(prog, relDir, cc.PropsType)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", cc.File, cc.Component, err)
			}
			src := propsTypesSource(Island{}, types)
			if err := writeGenerated(filepath.Join(root, filepath.FromSlash(cc.TypesFile)), src); err != nil {
				return err
			}
		}
		if err := fillLiveParamTSTypes(prog, cc); err != nil {
			return err
		}
		if err := writeGenerated(genTS, clientComponentTS(cc, script)); err != nil {
			return err
		}
	}

	// Page entries: component modules are imported for their custom element
	// definitions; the browser upgrades the server-rendered hosts directly. A
	// page with live/runtime features also imports the full boot entry.
	for _, ps := range p.pages {
		pageAbs := filepath.Join(root, filepath.FromSlash(ps.file))
		var sb strings.Builder
		sb.WriteString("// @tc-generated: overwritten by templatic generate from the page and its components.\n\n")
		imported := false
		for _, id := range ps.comps {
			var cc *clientComponent
			for _, c := range p.client {
				if c.ID == id {
					cc = c
					break
				}
			}
			if cc == nil {
				continue
			}
			compAbs := filepath.Join(root, filepath.FromSlash(cc.ScriptFile))
			rel := strings.TrimSuffix(relSlash(pageAbs, compAbs), ".ts")
			fmt.Fprintf(&sb, "import %q;\n", rel)
			imported = true
		}
		appAbs := filepath.Join(root, opts.ClientDir, "app.ts")
		if fileExists(appAbs) {
			fmt.Fprintf(&sb, "import %q;\n", strings.TrimSuffix(relSlash(pageAbs, appAbs), ".ts"))
			imported = true
		}
		if ps.needsBoot {
			bootAbs := filepath.Join(root, GenDir, "runtime", "boot.ts")
			fmt.Fprintf(&sb, "import %q;\n", relSlash(pageAbs, bootAbs))
			imported = true
		}
		if !imported {
			sb.WriteString("export {};\n")
		}
		if err := os.MkdirAll(filepath.Dir(pageAbs), 0o755); err != nil {
			return err
		}
		if err := writeGenerated(pageAbs, sb.String()); err != nil {
			return err
		}
	}
	return nil
}

func resetDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

func relDirSlash(root, dir string) string {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." {
		return "."
	}
	return filepath.ToSlash(rel)
}

func relSlash(fromFile, toFile string) string {
	rel, err := filepath.Rel(filepath.Dir(fromFile), toFile)
	if err != nil {
		return toFile
	}
	rel = filepath.ToSlash(rel)
	if !strings.HasPrefix(rel, "../") && !strings.HasPrefix(rel, "./") {
		rel = "./" + rel
	}
	return rel
}

func rebaseSourceRelative(src, genDir, sourceDir string, re *regexp.Regexp) string {
	return re.ReplaceAllStringFunc(src, func(m string) string {
		g := re.FindStringSubmatch(m)
		target := filepath.Join(sourceDir, filepath.FromSlash(g[3]))
		rel, err := filepath.Rel(genDir, target)
		if err != nil {
			return m
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, "../") && !strings.HasPrefix(rel, "./") {
			rel = "./" + rel
		}
		return g[1] + g[2] + rel + g[4]
	})
}

func clientComponentTS(cc *clientComponent, script string) string {
	imports, body := splitScriptImports(script)
	var sb strings.Builder
	sb.WriteString("// @tc-generated: overwritten by templatic generate from the component template.\n\n")
	if scriptUsesState(cc) {
		sb.WriteString("import { bindings, state as createState } from \"../runtime/components\";\n")
	} else {
		sb.WriteString("import { bindings } from \"../runtime/components\";\n")
	}
	sb.WriteString("import { readProps } from \"../runtime/props\";\n")
	if len(cc.LiveParams) > 0 {
		sb.WriteString("import { liveCell, readLiveProps } from \"../runtime/liveprops\";\n")
	}
	if cc.HasStyle {
		fmt.Fprintf(&sb, "import \"./%s.css\";\n", cc.Name)
	}
	if cc.PropsType != "" {
		fmt.Fprintf(&sb, "import type { %s } from \"./%s.types\";\n", cc.PropsType, cc.Name)
	}
	for _, imp := range imports {
		sb.WriteString(strings.TrimSpace(imp))
		sb.WriteString("\n")
	}
	sb.WriteString("\n")
	if !cc.HasScript {
		sb.WriteString("export {};\n")
		return sb.String()
	}
	propsType := "unknown"
	propsGeneric := "unknown"
	if cc.PropsType != "" {
		propsType = cc.PropsType + " | null"
		propsGeneric = cc.PropsType
	}
	fmt.Fprintf(&sb, "if (!customElements.get(%q)) {\n", cc.Tag)
	fmt.Fprintf(&sb, "\tcustomElements.define(\n\t\t%q,\n\t\tclass extends HTMLElement {\n", cc.Tag)
	sb.WriteString("\t\t\tprivate __bindings: ReturnType<typeof bindings> | undefined;\n\n")
	sb.WriteString("\t\t\tconnectedCallback(): void {\n")
	sb.WriteString("\t\t\t\tif (this.__bindings) return;\n")
	sb.WriteString("\t\t\t\tconst root = this;\n")
	fmt.Fprintf(&sb, "\t\t\t\tconst props = readProps<%s>(root);\n", propsGeneric)
	sb.WriteString("\t\t\t\tconst __bind = (this.__bindings = bindings(root));\n")
	if len(cc.LiveParams) > 0 {
		sb.WriteString("\t\t\t\tconst __live = readLiveProps(root);\n")
		for _, lp := range cc.LiveParams {
			fmt.Fprintf(&sb, "\t\t\t\tconst %s = liveCell<%s>(props, __live, %q);\n", lp.Name, lp.TSType, lp.Name)
			fmt.Fprintf(&sb, "\t\t\t\t__bind.onDispose(() => %s.dispose());\n", lp.Name)
		}
	}
	if scriptUsesState(cc) {
		sb.WriteString("\t\t\t\tconst state = createState;\n")
	}
	fmt.Fprintf(&sb, "\t\t\t\tconst onMount = (fn: (el: HTMLElement, props: %s) => void): void => { fn(root, props); };\n", propsType)
	sb.WriteString("\t\t\t\tconst onUnmount = (fn: () => void): void => { __bind.onDispose(fn); };\n")
	trimmed := dedentScript(body)
	if trimmed != "" {
		sb.WriteString(indentLines(trimmed, "\t\t\t\t"))
		sb.WriteString("\n")
	}
	for _, b := range cc.Bindings {
		switch b.Kind {
		case "text":
			fmt.Fprintf(&sb, "\t\t\t\t__bind.text(%q, %s);\n", b.Ref, b.Name)
		case "show":
			fmt.Fprintf(&sb, "\t\t\t\t__bind.show(%q, %s);\n", b.Ref, b.Name)
		case "value":
			fmt.Fprintf(&sb, "\t\t\t\t__bind.value(%q, %s);\n", b.Ref, b.Name)
		case "on":
			fmt.Fprintf(&sb, "\t\t\t\t__bind.on(%q, %q, %s);\n", b.Ref, b.Event, b.Name)
		}
	}
	sb.WriteString("\t\t\t}\n\n")
	sb.WriteString("\t\t\tdisconnectedCallback(): void {\n")
	sb.WriteString("\t\t\t\tthis.__bindings?.dispose();\n")
	sb.WriteString("\t\t\t\tthis.__bindings = undefined;\n")
	sb.WriteString("\t\t\t}\n")
	sb.WriteString("\t\t},\n\t);\n}\n")
	return sb.String()
}

// splitScriptImports moves top-level import declarations out of a component script
// body so the body can be wrapped in a lifecycle function.
func splitScriptImports(script string) (imports []string, body string) {
	lines := strings.Split(script, "\n")
	var kept []string
	for i := 0; i < len(lines); i++ {
		trim := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trim, "import ") {
			decl := lines[i]
			for {
				t := strings.TrimSpace(decl)
				hasQuote := strings.Count(decl, "\"") >= 2 || strings.Count(decl, "'") >= 2
				if hasQuote || strings.HasSuffix(t, ";") || strings.HasSuffix(t, "}") {
					// A named import can span lines; keep reading while braces are open.
					if strings.Count(decl, "{") > strings.Count(decl, "}") && i+1 < len(lines) {
						i++
						decl += "\n" + lines[i]
						continue
					}
					break
				}
				if i+1 >= len(lines) {
					break
				}
				i++
				decl += "\n" + lines[i]
			}
			imports = append(imports, decl)
			continue
		}
		kept = append(kept, lines[i])
	}
	return imports, strings.Join(kept, "\n")
}

func dedentScript(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	min := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := 0
		for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
			n++
		}
		if min < 0 || n < min {
			min = n
		}
	}
	if min > 0 {
		for i, l := range lines {
			if len(l) >= min {
				lines[i] = l[min:]
			} else {
				lines[i] = ""
			}
		}
	}
	return strings.Join(lines, "\n")
}

func scriptUsesState(cc *clientComponent) bool {
	return strings.Contains(cc.Script, "state(")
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
