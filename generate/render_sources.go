package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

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
			shapes, err := projectedPropsTypes(prog, cc)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", cc.File, cc.Component, err)
			}
			src := propsTypesSource(shapes)
			if err := writeGenerated(filepath.Join(root, filepath.FromSlash(cc.TypesFile)), src); err != nil {
				return err
			}
		}
		if len(cc.cells) > 0 {
			if err := resolveClientCells(prog, cc); err != nil {
				return fmt.Errorf("%s: %s: %w", cc.File, cc.Component, err)
			}
		}
		if err := writeGenerated(genTS, clientComponentTS(cc, script)); err != nil {
			return err
		}
	}

	// Page entries: component modules are imported for their custom element
	// definitions; the browser upgrades the server-rendered hosts directly.
	// Generated behavior imports only the runtime modules it uses.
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
		runtimePath := func(name string) string {
			return relSlash(pageAbs, filepath.Join(root, GenDir, "runtime", name))
		}
		navLive := ps.runtime.navigation && (ps.runtime.live || ps.runtime.forms)
		if ps.runtime.navigation {
			fmt.Fprintf(&sb, "import { wireNavigation } from %q;\n", strings.TrimSuffix(runtimePath("navigation.ts"), ".ts"))
			if navLive {
				fmt.Fprintf(&sb, "import { applyLiveNavigation } from %q;\n", strings.TrimSuffix(runtimePath("live-navigation.ts"), ".ts"))
			}
			imported = true
		}
		if ps.runtime.forms {
			fmt.Fprintf(&sb, "import { wireForms } from %q;\n", strings.TrimSuffix(runtimePath("forms.ts"), ".ts"))
			sb.WriteString("wireForms();\n")
		}
		if ps.runtime.live || ps.runtime.forms {
			fmt.Fprintf(&sb, "import { startLive } from %q;\n", strings.TrimSuffix(runtimePath("connect.ts"), ".ts"))
			sb.WriteString("startLive();\n")
			imported = true
		}
		if navLive {
			sb.WriteString("wireNavigation(applyLiveNavigation);\n")
		} else if ps.runtime.navigation {
			sb.WriteString("wireNavigation();\n")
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
	if cc.HasScript {
		sb.WriteString("import { ComponentElement } from \"../runtime/component-element\";\n")
		if scriptUsesState(cc) {
			sb.WriteString("import { type Bindings as __Bindings, state as createState } from \"../runtime/components\";\n")
		} else {
			sb.WriteString("import type { Bindings as __Bindings } from \"../runtime/components\";\n")
		}
	}
	if len(cc.cells) > 0 {
		sb.WriteString("import { componentCell, componentCellKey } from \"../runtime/component-cells\";\n")
	}
	if cc.HasStyle {
		fmt.Fprintf(&sb, "import \"./%s.css\";\n", cc.Name)
	}
	if cc.projection != nil {
		sb.WriteString("import { readProps } from \"../runtime/props\";\n")
		fmt.Fprintf(&sb, "import type { %s as __ClientProps } from \"./%s.types\";\n", clientPropsType, cc.Name)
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
	sb.WriteString(cc.cellTypes)
	lifecycleParams, lifecycleArgs := "el: HTMLElement", "root"
	if cc.projection != nil {
		lifecycleParams += ", props: __ClientProps | null"
		lifecycleArgs += ", props"
	}
	fmt.Fprintf(&sb, "if (!customElements.get(%q)) {\n", cc.Tag)
	fmt.Fprintf(&sb, "\tcustomElements.define(\n\t\t%q,\n\t\tclass extends ComponentElement {\n", cc.Tag)
	if cc.RootSelector != "" {
		fmt.Fprintf(&sb, "\t\t\tprotected override readonly rootSelector = %q;\n\n", cc.RootSelector)
	}
	if len(cc.cells) > 0 {
		sb.WriteString("\t\t\tprotected override bindingKey(): string { return componentCellKey(this); }\n\n")
	}
	sb.WriteString("\t\t\tprotected override setup(root: HTMLElement, __bind: __Bindings): (() => void) | undefined {\n")
	if cc.projection != nil {
		sb.WriteString("\t\t\t\tlet props = readProps<__ClientProps>(this);\n")
	}
	var refs strings.Builder
	for _, b := range cc.Bindings {
		if b.Kind != "this" {
			continue
		}
		method := "element"
		if b.Repeated {
			method = "elements"
		}
		fmt.Fprintf(&refs, "\t\t\t\t\tget %s() { return __bind.%s(%q, %q); },\n", b.Name, method, b.Ref, b.Tag)
	}
	if refs.Len() > 0 {
		sb.WriteString("\t\t\t\tconst refs = {\n")
		sb.WriteString(refs.String())
		sb.WriteString("\t\t\t\t};\n")
	}
	for _, cell := range cc.cells {
		fmt.Fprintf(&sb, "\t\t\t\tconst %s = componentCell<%s>(this, %q);\n", cell.name, cell.tsType, cell.name)
		fmt.Fprintf(&sb, "\t\t\t\t__bind.onDispose(() => %s.dispose());\n", cell.name)
	}
	if scriptUsesState(cc) {
		sb.WriteString("\t\t\t\tconst state = createState;\n")
	}
	fmt.Fprintf(&sb, "\t\t\t\tconst onMount = (fn: (%s) => void): void => { fn(%s); };\n", lifecycleParams, lifecycleArgs)
	fmt.Fprintf(&sb, "\t\t\t\tconst __updates: Array<(%s) => void> = [];\n", lifecycleParams)
	sb.WriteString("\t\t\t\tconst onUpdate = (fn: typeof __updates[number]): void => { __updates.push(fn); };\n")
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
	sb.WriteString("\t\t\t\treturn () => {\n")
	if cc.projection != nil {
		sb.WriteString("\t\t\t\t\tprops = readProps<__ClientProps>(this);\n")
	}
	if len(cc.Bindings) > 0 {
		sb.WriteString("\t\t\t\t\t__bind.refresh();\n")
	}
	fmt.Fprintf(&sb, "\t\t\t\t\tfor (const fn of __updates) fn(%s);\n", lifecycleArgs)
	sb.WriteString("\t\t\t\t};\n")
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
			// Keep a directive comment immediately above an import attached to it.
			var prefix []string
			for len(kept) > 0 {
				last := strings.TrimSpace(kept[len(kept)-1])
				if !strings.HasPrefix(last, "//") {
					break
				}
				prefix = append([]string{kept[len(kept)-1]}, prefix...)
				kept = kept[:len(kept)-1]
			}
			decl := strings.Join(prefix, "\n")
			if decl != "" {
				decl += "\n"
			}
			decl += lines[i]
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
