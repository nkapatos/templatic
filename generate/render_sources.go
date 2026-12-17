package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
		goPath := strings.TrimSuffix(abs, ".templ") + "_templ.go"
		if err := writeAtomic(goPath, formatted); err != nil {
			return err
		}
		s.Emitted = append(s.Emitted, strings.TrimSuffix(rel, ".templ")+"_templ.go")

		var decls []string
		decls = append(decls, u.extra...)
		for i, node := range tf.Nodes {
			comp, ok := node.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			spec, isIsland := u.islands[i]
			region, isRegion := u.regions[i]
			if !isIsland && !isRegion {
				continue
			}
			sig, err := parseComponentSig(comp.Expression.Value)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", rel, componentName(comp), err)
			}
			var d string
			if isRegion {
				d, err = regionDecl(region, sig)
			} else {
				d, err = islandConstructor(spec, sig)
			}
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			decls = append(decls, d)
		}
		genPath := strings.TrimSuffix(abs, ".templ") + "_tc.go"
		wrote, unresolved, err := writeGenGo(genPath, formatted, decls)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if len(unresolved) > 0 {
			*pending = append(*pending, unresolvedQuals{rel: rel, genPath: genPath, names: unresolved})
		}
		if wrote {
			s.Emitted = append(s.Emitted, strings.TrimSuffix(rel, ".templ")+"_tc.go")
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
		if err := writeGenerated(genTS, clientComponentTS(cc, script)); err != nil {
			return err
		}
	}

	// Page entries: component modules statically imported. A static page only
	// brings in the component mount runtime; a page with live/runtime features
	// also imports the full boot entry.
	for _, ps := range p.pages {
		pageAbs := filepath.Join(root, filepath.FromSlash(ps.file))
		var sb strings.Builder
		sb.WriteString("// @tc-generated: overwritten by templatic generate from the page and its components.\n\n")
		var relToComp []string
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
			relToComp = append(relToComp, relSlash(pageAbs, compAbs))
		}
		appAbs := filepath.Join(root, opts.ClientDir, "app.ts")
		if fileExists(appAbs) {
			fmt.Fprintf(&sb, "import %q;\n", relSlash(pageAbs, appAbs))
		}
		if ps.needsBoot {
			bootAbs := filepath.Join(root, GenDir, "runtime", "boot.ts")
			fmt.Fprintf(&sb, "import %q;\n", relSlash(pageAbs, bootAbs))
		}
		for _, r := range relToComp {
			fmt.Fprintf(&sb, "import %q;\n", r)
		}
		if !ps.needsBoot {
			compRuntime := filepath.Join(root, GenDir, "runtime", "components.ts")
			fmt.Fprintf(&sb, "import { scanComponents } from %q;\n", strings.TrimSuffix(relSlash(pageAbs, compRuntime), ".ts"))
			sb.WriteString("\nconst mount = (): void => scanComponents(document);\n")
			sb.WriteString("if (document.readyState === \"loading\") document.addEventListener(\"DOMContentLoaded\", mount, { once: true });\n")
			sb.WriteString("else mount();\n")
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
	if len(cc.Bindings) > 0 {
		sb.WriteString("import { defineComponent, state as createState, wireBindings } from \"../runtime/components\";\n")
	} else {
		sb.WriteString("import { defineComponent } from \"../runtime/components\";\n")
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
	fmt.Fprintf(&sb, "defineComponent(%q, {\n", cc.ID)
	propsType := "unknown"
	if cc.PropsType != "" {
		propsType = cc.PropsType + " | null"
	}
	if len(cc.Params) > 0 {
		fmt.Fprintf(&sb, "\tmounted(root: HTMLElement, props: %s): void | (() => void) {\n", propsType)
	} else {
		sb.WriteString("\tmounted(root: HTMLElement, props: unknown): void | (() => void) {\n")
	}
	sb.WriteString("\t\t// Component scripts run with the SSR root element and the server-provided props in scope.\n")
	if len(cc.Bindings) > 0 {
		sb.WriteString("\t\tconst state = createState;\n")
	}
	fmt.Fprintf(&sb, "\t\tconst onMount = (fn: (el: HTMLElement, props: %s) => void): void => { fn(root, props); };\n", propsType)
	sb.WriteString("\t\tconst cleanups: Array<() => void> = [];\n")
	sb.WriteString("\t\tconst onUnmount = (fn: () => void): void => { cleanups.push(fn); };\n")
	trimmed := dedentScript(body)
	if trimmed != "" {
		sb.WriteString(indentLines(trimmed, "\t\t"))
		sb.WriteString("\n")
	}
	if len(cc.Bindings) > 0 {
		fmt.Fprintf(&sb, "\t\twireBindings(root, { %s }, (fn) => cleanups.push(fn));\n", strings.Join(cc.Bindings, ", "))
	}
	sb.WriteString("\t\treturn () => { for (const fn of cleanups.splice(0)) fn(); };\n")
	sb.WriteString("\t},\n});\n")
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
