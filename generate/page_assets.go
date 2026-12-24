package generate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

type clientComponent struct {
	ID           string
	Component    string
	Name         string
	File         string
	Dir          string
	Script       string
	CSS          string
	Tag          string // custom element tag for scripted components
	RootSelector string // scope when the host sits inside the authored root
	ScriptFile   string // GenDir-relative slash path
	StyleFile    string // GenDir-relative slash path
	TypesFile    string // GenDir-relative slash path for projected props
	HasScript    bool
	HasStyle     bool
	Bindings     []clientBinding // declarative bindings lowered from template directives
	projection   *propsProjection
	cells        []cellBinding
	cellTypes    string
}

type sourceUnit struct {
	pf              *parsedFile
	templatic       bool
	attrProbePrefix string
	extra           []string
	ciByNode        map[int]*compInfo
}

type prepared struct {
	root      string
	module    string
	units     []*sourceUnit
	comps     []*compInfo
	client    []*clientComponent
	byComp    map[*compInfo]*clientComponent
	pages     []*pageSpec
	pageByCi  map[*compInfo]*pageSpec
	clientDir string // root-relative generated components dir under GenDir
}

type pageSpec struct {
	ID      string
	ci      *compInfo
	spec    Page
	comps   []string
	file    string // GenDir-relative slash path
	runtime runtimeAssets
}

func componentID(ci *compInfo, root string) string {
	rel, err := filepath.Rel(root, ci.dir)
	if err != nil || rel == "." {
		return ci.name
	}
	return filepath.ToSlash(rel) + "/" + ci.name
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
func prepareRun(opts Options, files []string) (*prepared, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, err
	}
	module, err := modulePathAt(root)
	if err != nil {
		return nil, err
	}
	p := &prepared{root: root, module: module, byComp: map[*compInfo]*clientComponent{}, pageByCi: map[*compInfo]*pageSpec{}, clientDir: GenDir + "/components"}
	index := map[string]*compInfo{}
	var all []*compInfo

	for _, rel := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		isTemplatic := templcsyntax.IsTemplc(rel)
		src, err := os.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		tf, err := templcsyntax.Parse(rel, src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		tf.Filepath = abs
		if len(tf.Diagnostics) > 0 {
			d := tf.Diagnostics[0]
			return nil, fmt.Errorf("%s:%d:%d: %s", rel, d.Position.Line+1, d.Position.Col+1, d.Message)
		}
		if strings.Contains(templateText(tf.TemplateFile), "//templatic:") {
			return nil, fmt.Errorf("%s: templatic pragmas are not supported", rel)
		}
		pf := &parsedFile{abs: abs, rel: rel, tf: tf, imports: templImports(tf.TemplateFile, root, module), templatic: isTemplatic}
		u := &sourceUnit{pf: pf, templatic: isTemplatic, ciByNode: map[int]*compInfo{}}
		if isTemplatic {
			u.attrProbePrefix = attributeProbePrefix(src)
		}
		for i, node := range tf.Nodes {
			comp, ok := node.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			ci := &compInfo{comp: comp, file: pf, name: componentName(comp), dir: filepath.Dir(abs)}
			key := ci.dir + "\x00" + ci.name
			if prev, dup := index[key]; dup {
				return nil, fmt.Errorf("%s: %s: component already declared in %s", rel, ci.name, prev.file.rel)
			}
			index[key] = ci
			u.ciByNode[i] = ci
			all = append(all, ci)
		}
		p.units = append(p.units, u)
	}

	// Templc components own their script/style blocks; plain templ components keep theirs.
	for _, ci := range all {
		u := unitOf(p, ci)
		if u == nil {
			continue
		}
		if !u.templatic {
			ci.kept = ci.comp.Children
			continue
		}
		keep, scripts, styles, err := takeComponentResources(ci.comp.Children)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", ci.file.rel, ci.name, err)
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
		if !ci.hasMarkup {
			ci.comp.Children = nil
			ci.kept = nil
		}
	}
	p.comps = all

	// Find pages from Go handler calls.
	pageRoots, err := findPageComponents(root, module, p)
	if err != nil {
		return nil, err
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

	// Directives can consume generated live signals without an authored script.
	seenTags := map[string]*clientComponent{}
	for _, ci := range all {
		if !ci.hasMarkup {
			continue
		}
		if u := unitOf(p, ci); u == nil || !u.templatic {
			continue
		}
		scripts, styles := effectiveResources(ci)
		script := strings.Join(scripts, "\n\n")
		css := strings.Join(styles, "\n")
		id := componentID(ci, root)
		bindings, navigation, projection, cells := compileDirectives(ci.file.tf.Targets[ci.comp], id)
		ci.navigation = navigation
		hasScript := len(bindings) > 0 || strings.TrimSpace(script) != ""
		if projection != nil && !hasScript {
			return nil, fmt.Errorf("%s: %s: client:props requires a component script or binding", ci.file.rel, ci.name)
		}
		if len(cells) > 0 && !hasScript {
			return nil, fmt.Errorf("%s: %s: client:cell requires a component script or binding", ci.file.rel, ci.name)
		}
		if !hasScript && strings.TrimSpace(css) == "" {
			continue
		}
		tag := ""
		if hasScript {
			tag = componentTag(id)
			if prev, dup := seenTags[tag]; dup {
				return nil, fmt.Errorf("%s: %s: custom element tag %q is already used by %s (%s)", ci.file.rel, ci.name, tag, prev.File, prev.Component)
			}
		}
		cc := &clientComponent{
			ID:         id,
			Component:  ci.name,
			Name:       sanitizeID(id),
			File:       ci.file.rel,
			Dir:        ci.dir,
			Script:     script,
			CSS:        css,
			Tag:        tag,
			HasScript:  hasScript,
			HasStyle:   strings.TrimSpace(css) != "",
			Bindings:   bindings,
			projection: projection,
			cells:      cells,
		}
		if hasScript {
			seenTags[tag] = cc
		}
		if err := validateComponentSig(ci.comp.Expression.Value); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", ci.file.rel, ci.name, err)
		}
		if cc.HasScript {
			if err := markClientRoot(ci, cc); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", ci.file.rel, ci.name, err)
			}
			if cc.RootSelector == "" {
				cc.CSS = tag + " { display: contents; }\n" + cc.CSS
				cc.HasStyle = true
			}
		}
		gen := p.clientDir + "/" + cc.Name + ".ts"
		cc.ScriptFile = gen
		if cc.HasStyle {
			cc.StyleFile = p.clientDir + "/" + cc.Name + ".css"
		}
		if projection != nil {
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

	return p, nil
}

func (p *prepared) resolvePageAssets(prog *program) {
	runtime := p.runtimeAssets(prog)
	for _, ps := range p.pages {
		seen := map[*compInfo]bool{}
		var ids []string
		var walk func(*compInfo)
		walk = func(ci *compInfo) {
			if ci == nil || seen[ci] {
				return
			}
			seen[ci] = true
			ps.runtime.navigation = ps.runtime.navigation || ci.navigation
			if cc := p.byComp[ci]; cc != nil {
				ids = append(ids, cc.ID)
				ps.runtime.live = ps.runtime.live || len(cc.cells) > 0
			}
			if assets := runtime[ci]; assets != nil {
				ps.runtime.live = ps.runtime.live || assets.live
				ps.runtime.forms = ps.runtime.forms || assets.forms
				for _, ref := range assets.refs {
					walk(ref)
				}
			}
			for _, ref := range ci.refs {
				walk(ref)
			}
		}
		walk(ps.ci)
		ps.comps = ids
		ps.spec.Components = append([]string(nil), ids...)
		ps.file = GenDir + "/pages/" + ps.ID + ".ts"
	}
}

func unitOf(p *prepared, ci *compInfo) *sourceUnit {
	for _, u := range p.units {
		if u.pf == ci.file {
			return u
		}
	}
	return nil
}

func markClientRoot(ci *compInfo, cc *clientComponent) error {
	host := &parser.Element{Name: cc.Tag}
	var marker parser.Node
	if cc.projection != nil {
		marker = &parser.TemplElementExpression{Expression: parser.Expression{Value: cc.projection.marker(cc.ID)}}
	}
	cellMarkers := map[*parser.Element][]parser.Node{}
	for _, binding := range cc.cells {
		cellMarkers[binding.element] = append(cellMarkers[binding.element], binding.marker())
	}
	row, hasRow := componentRowRoot(ci.kept)
	if hasRow {
		if row == nil {
			return fmt.Errorf("a scripted table row component must render a single literal <tr> root")
		}
		for _, child := range row.Children {
			cell, ok := child.(*parser.Element)
			if !ok || cell.SelfClosing || (cell.Name != "td" && cell.Name != "th") {
				continue
			}
			// A custom element is valid inside a cell but is foster-parented out of a table around a row.
			host.Attributes = []parser.Attribute{&parser.BoolConstantAttribute{Key: parser.ConstantAttributeKey{Name: "hidden"}}}
			if marker != nil {
				host.Children = append(host.Children, marker)
			}
			host.Children = append(host.Children, cellMarkers[row]...)
			cell.Children = slices.Insert(cell.Children, 0, parser.Node(host))
			row.Attributes = append(row.Attributes, &parser.ConstantAttribute{
				Key: parser.ConstantAttributeKey{Name: "data-tc-scope"}, Value: cc.Tag,
			})
			cc.RootSelector = "tr[data-tc-scope=" + cc.Tag + "]"
			return nil
		}
		return fmt.Errorf("a scripted <tr> needs a direct <td> or <th> to host its script")
	}
	for _, n := range ci.kept {
		// Evaluate alongside the authored element, after any preceding Go code.
		if el, ok := n.(*parser.Element); ok {
			if cc.projection != nil && cc.projection.element == el {
				host.Children = append(host.Children, marker)
			}
			host.Children = append(host.Children, cellMarkers[el]...)
		}
		host.Children = append(host.Children, n)
	}
	ci.comp.Children = []parser.Node{host}
	ci.kept = ci.comp.Children
	return nil
}

func componentRowRoot(nodes []parser.Node) (root *parser.Element, hasRow bool) {
	var rendered int
	for _, n := range nodes {
		switch x := n.(type) {
		case *parser.Whitespace, *parser.GoCode, *parser.HTMLComment:
			continue
		case *parser.Element:
			if x.Name == "tr" {
				root, hasRow = x, true
			}
		case *parser.IfExpression, *parser.ForExpression, *parser.SwitchExpression:
			_, nested := componentRowRoot(n.(parser.CompositeNode).ChildNodes())
			hasRow = hasRow || nested
		}
		rendered++
	}
	if rendered != 1 {
		root = nil
	}
	return root, hasRow
}

// --- page discovery from the app's Go handlers ---

func templateText(tf *parser.TemplateFile) string {
	var b bytes.Buffer
	_ = tf.Write(&b)
	return b.String()
}
