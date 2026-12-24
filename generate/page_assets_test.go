package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPragmaFreeComponentsGetPageEntryAndResourceOwnership(t *testing.T) {
	opts := testAppOpts(t)
	// Remove the legacy pragma fixtures so only the standard component path runs.
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(opts.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("widgets/page.templc", `package widgets

import (
	"strconv"
	"github.com/nkapatos/templatic"
)

type Props struct {
	Count int `+"`json:\"count\"`"+`
}

templc Page() {
	<!DOCTYPE html>
	<html>
		<head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})</head>
		<body>@Counter(Props{Count: 1})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</body>
	</html>
}

templc Counter(props Props) {
	<div class="counter" client:props={ props }>
		<span>{ strconv.Itoa(props.Count) }</span>
	</div>
	<script>
		const n = props?.count ?? 0;
		root.dataset.count = String(n);
	</script>
	<style>
		.counter { color: red; }
	</style>
}
`)
	write("main.go", `package main

import (
	"net/http"
	"github.com/a-h/templ"
	"testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(widgets.Page()))
	_ = mux
}
`)
	s, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Pages) != 1 || s.Pages[0].ID != "widgets/Page" {
		t.Fatalf("pages = %#v", s.Pages)
	}
	goOut := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	if strings.Contains(goOut, "root.dataset") || strings.Contains(goOut, "color: red") {
		t.Fatal("component script/style leaked into generated Go")
	}
	if !strings.Contains(goOut, `tc-widgets-counter`) || strings.Contains(goOut, "data-tc-component") {
		t.Fatalf("scripted component must render as its custom element host without a mount marker:\n%s", goOut)
	}
	comp := read(t, filepath.Join(opts.Root, ".templatic", "components", "widgets_Counter.ts"))
	if !strings.Contains(comp, `customElements.define(`) || !strings.Contains(comp, `"tc-widgets-counter"`) ||
		!strings.Contains(comp, "extends ComponentElement") || !strings.Contains(comp, "readProps<__ClientProps>(this)") ||
		strings.Contains(comp, "defineComponent") || strings.Contains(comp, "scanComponents") {
		t.Fatalf("component module wrong:\n%s", comp)
	}
	page := read(t, filepath.Join(opts.Root, ".templatic", "pages", "widgets", "Page.ts"))
	if strings.Contains(page, "boot.ts") {
		t.Fatalf("static page must not import the full boot runtime:\n%s", page)
	}
	if !strings.Contains(page, "widgets_Counter\"") || strings.Contains(page, "mount as __m0") || strings.Contains(page, "__hydrate") || strings.Contains(page, "scanComponents") {
		t.Fatalf("page entry must import the component module for its custom element definition:\n%s", page)
	}
	mods := entriesOf(t, opts.Root)
	mod := mods["pages/widgets/Page"]
	if mod.File == "" || len(mod.CSS) != 1 {
		t.Fatalf("page module = %#v, want one JS and one CSS", mod)
	}
	if _, ok := mods["components/widgets_Counter"]; ok {
		t.Fatal("component must not be a bundle entry")
	}
	if _, ok := os.Stat(filepath.Join(opts.Root, "client", "widgets")); !os.IsNotExist(ok) {
		t.Fatal("generator must not scaffold client component files")
	}
}

func TestPageAssetsArePerPageWithSharedChunksAndGlobalApp(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(opts.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("widgets/pages.templc", `package widgets

import "github.com/nkapatos/templatic"

templc PageA() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})</head>
	<body>@A()<hr/>@Shared()@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</body></html>
}

templc PageB() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})</head>
	<body>@B()<hr/>@Shared()@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</body></html>
}

templc A() {<div class="a">A</div><script>root.dataset.a = "1";</script><style>.a{color:red}</style>}
templc B() {<div class="b">B</div><script>root.dataset.b = "1";</script><style>.b{color:blue}</style>}
templc Shared() {<div class="s">S</div><script>root.dataset.s = "1";</script><style>.s{color:green}</style>}
`)
	write("main.go", `package main

import (
	"net/http"
	"github.com/a-h/templ"
	"testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /a", templ.Handler(widgets.PageA()))
	mux.Handle("GET /b", templ.Handler(widgets.PageB()))
	_ = mux
}
`)
	write("client/app.ts", `import "./app.css";
console.log("global app");
`)
	write("client/app.css", `.app { color: black; }
`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	pageA := read(t, filepath.Join(opts.Root, ".templatic", "pages", "widgets", "PageA.ts"))
	pageB := read(t, filepath.Join(opts.Root, ".templatic", "pages", "widgets", "PageB.ts"))
	for _, tc := range []struct {
		name, src string
		want      []string
		avoid     []string
	}{
		{"A", pageA, []string{"widgets_A", "widgets_Shared", "client/app"}, []string{"widgets_B", "runtime/boot"}},
		{"B", pageB, []string{"widgets_B", "widgets_Shared", "client/app"}, []string{"widgets_A", "runtime/boot"}},
	} {
		for _, w := range tc.want {
			if !strings.Contains(tc.src, w) {
				t.Fatalf("page %s missing %s:\n%s", tc.name, w, tc.src)
			}
		}
		for _, a := range tc.avoid {
			if strings.Contains(tc.src, a) {
				t.Fatalf("page %s must not import %s:\n%s", tc.name, a, tc.src)
			}
		}
	}
	mods := entriesOf(t, opts.Root)
	ma, mb := mods["pages/widgets/PageA"], mods["pages/widgets/PageB"]
	if ma.File == "" || mb.File == "" || len(ma.CSS) == 0 || len(mb.CSS) == 0 {
		t.Fatalf("page modules wrong: A=%#v B=%#v all=%#v", ma, mb, mods)
	}
	if len(ma.Imports) == 0 {
		t.Fatalf("shared components/runtime should produce imports: %#v", ma)
	}
	if ma.File == mb.File || strings.Join(ma.CSS, ",") == strings.Join(mb.CSS, ",") {
		t.Fatalf("pages must have distinct JS and CSS assets: A=%#v B=%#v", ma, mb)
	}
}

func TestResourceOnlyComponentsHoistIntoComposingComponent(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(opts.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("behaviors/beh.templc", `package behaviors

import "github.com/nkapatos/templatic"

templc Script() {
	<script>
		import { bump } from "../client/external";
		bump(root);
	</script>
}

templc Style() {
	<style>.counter { color: red; }</style>
}

templc Page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})</head>
	<body>@Counter()@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</body></html>
}

templc Counter() {
	<div class="counter">Counter</div>
	@Script()
	@Style()
}
`)
	write("client/external.ts", `export function bump(root: HTMLElement): void { root.dataset.touched = "1"; }
`)
	write("main.go", `package main

import (
	"net/http"
	"github.com/a-h/templ"
	"testdata.example/templatic-app/behaviors"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(behaviors.Page()))
	_ = mux
}
`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	comp := read(t, filepath.Join(opts.Root, ".templatic", "components", "behaviors_Counter.ts"))
	if !strings.Contains(comp, "bump(root)") || !strings.Contains(comp, "behaviors_Counter.css") {
		t.Fatalf("composed resources missing from Counter module:\n%s", comp)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, ".templatic", "components", "behaviors_Script.ts")); !os.IsNotExist(err) {
		t.Fatal("resource-only component must not get its own client module")
	}
	page := read(t, filepath.Join(opts.Root, ".templatic", "pages", "behaviors", "Page.ts"))
	if !strings.Contains(page, "behaviors_Counter") || strings.Contains(page, "behaviors_Script") {
		t.Fatalf("page entry wrong:\n%s", page)
	}
	css := read(t, filepath.Join(opts.Root, ".templatic", "components", "behaviors_Counter.css"))
	if !strings.Contains(css, "color: red") {
		t.Fatalf("composed style missing:\n%s", css)
	}
}

func TestPageEntryUsesTemplHandlerBoundary(t *testing.T) {
	opts := testAppOpts(t)
	if err := os.WriteFile(filepath.Join(opts.Root, "main.go"), []byte(`package main

import (
	"net/http"

	view "github.com/nkapatos/templatic/templc"
	panel "testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /", view.Handler(panel.Page()))
	mux.HandleFunc("GET /card", func(w http.ResponseWriter, r *http.Request) {
		_ = panel.UserCard(panel.CardProps{}).Render(r.Context(), w)
	})
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Pages) != 1 || s.Pages[0].ID != "widgets/Page" {
		t.Fatalf("pages = %#v, want only widgets/Page", s.Pages)
	}
	mods := entriesOf(t, opts.Root)
	if mods["pages/widgets/Page"].File == "" {
		t.Fatal("missing page bundle for the component passed to Handler")
	}
	if _, ok := mods["pages/widgets/UserCard"]; ok {
		t.Fatal("direct Render must not create a page bundle")
	}
}

func TestPageHandlerDeclaredInTemplGoBlock(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	p := filepath.Join(opts.Root, "widgets", "page.templc")
	body := `package widgets

import (
	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"
)

var Page = templ.Handler(page())

templc page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})</head>
	<body>@Thing()@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</body></html>
}

templc Thing() {<div>thing</div><script>root.dataset.t = "1";</script>}
`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Pages) != 1 || s.Pages[0].ID != "widgets/page" {
		t.Fatalf("pages = %#v", s.Pages)
	}
}

func TestDirectiveBindingsAreWiredIntoGeneratedComponent(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	templFile := filepath.Join(opts.Root, "widgets", "page.templc")
	body := `package widgets

import "github.com/nkapatos/templatic"

type Props struct {
	Count int ` + "`json:\"count\"`" + `
}

templc Page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</head>
	<body>@Counter(Props{Count: 1})</body></html>
}

templc Counter(props Props) {
	<div class="counter" client:props={ props }>
		<span bind:text="count">{ "1" }</span>
		<input bind:value="name"/>
		<p bind:show="saved">saved</p>
		<button on:click="increment">+</button>
	</div>
	<script>
		const count = state(props?.count ?? 0);
		const name = state("");
		const saved = state(false);
		const increment = () => { count.value += 1; saved.value = true; };
	</script>
}
`
	if err := os.WriteFile(templFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	mainFile := filepath.Join(opts.Root, "main.go")
	mainBody := `package main

import (
	"net/http"
	"github.com/a-h/templ"
	"testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(widgets.Page()))
	_ = mux
}
`
	if err := os.WriteFile(mainFile, []byte(mainBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	comp := read(t, filepath.Join(opts.Root, ".templatic", "components", "widgets_Counter.ts"))
	for _, want := range []string{
		`state as createState`,
		`__bind.text("widgets_Counter_r1", count);`,
		`__bind.value("widgets_Counter_r2", name);`,
		`__bind.show("widgets_Counter_r3", saved);`,
		`__bind.on("widgets_Counter_r4", "click", increment);`,
		`protected override setup(root: HTMLElement, __bind: __Bindings)`,
	} {
		if !strings.Contains(comp, want) {
			t.Fatalf("generated component missing %q:\n%s", want, comp)
		}
	}
	if strings.Contains(comp, "wireBindings") || strings.Contains(comp, "data-tc-component") {
		t.Fatal("generated component must not use a runtime attribute binder or mount marker")
	}
	goOut := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	for _, attr := range []string{"bind:text", "bind:value", "bind:show", "on:click"} {
		if strings.Contains(goOut, attr) {
			t.Fatalf("SSR markup must not emit directive %s:\n%s", attr, goOut)
		}
	}
}

func TestDirectiveTargetsMustResolveInScript(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(body string) {
		t.Helper()
		p := filepath.Join(opts.Root, "widgets", "page.templc")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`package widgets

import "github.com/nkapatos/templatic"

templc Page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</head>
	<body>@Counter()</body></html>
}

templc Counter() {
	<button on:click="missing">+</button>
	<script>
		const increment = () => {};
	</script>
}
`)
	if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "TypeScript validation failed") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing handler error = %v", err)
	}
	write(`package widgets

import "github.com/nkapatos/templatic"

templc Page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</head>
	<body>@Counter()</body></html>
}

templc Counter() {
	<span bind:text="count">0</span>
	<script>
		const count = 1;
	</script>
}
`)
	if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "TypeScript validation failed") {
		t.Fatalf("non-signal bind error = %v", err)
	}
}

func TestSharedLayoutBundlesOnlyUsedClientRuntime(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(opts.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("widgets/page.templc", `package widgets

import (
	"strconv"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"
)

var count *live.Cell[int]

templc Page() {
	@Layout(false) {
		<p>Live: { strconv.Itoa(count.Get()) }</p>
	}
}

templc LivePage() {
	@Layout(true) {
		<p>Live: @count</p>
	}
}

templc HookPage() {
	@Layout(true) {
		<p>Live: @count</p>
		@HookExample("server")
		@HookRegistration()
	}
}

templc HookExample(label string) {
	<span hook:example={ label } hook:hint></span>
}

templc HookRegistration() {
	<script>
		import { defineHook } from "templatic/hooks";
		defineHook("example", { mounted: ({ el }) => el.setAttribute("data-mounted", "yes") });
	</script>
}

templc Layout(enabled bool) {
	<!DOCTYPE html>
	<html>
		<head>
			@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})
			if enabled {
				@templatic.Boot(templatic.BootOptions{Live: "/live", Assets: "/_templatic"})
			} else {
				@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})
			}
		</head>
		<body>@Counter(){ children... }</body>
	</html>
}

templc Counter() {
	<span bind:text="count">0</span>
	<button on:click="inc">+</button>
	<script>
		import { on } from "templatic";
		const count = state(0);
		const inc = () => { count.value += 1; };
		onUnmount(on("resume", inc));
	</script>
}
`)
	write("main.go", `package main

import (
	"net/http"
	"github.com/nkapatos/templatic/templ"
	"testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(widgets.Page()))
	mux.Handle("GET /live", templ.Handler(widgets.LivePage()))
	mux.Handle("GET /hooks", templ.Handler(widgets.HookPage()))
}
`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	output := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	for _, want := range []string{"data-tc-hook-args", "data-tc-hook", "example hint", `"example": (label)`} {
		if !strings.Contains(output, want) {
			t.Errorf("Go output is missing %q", want)
		}
	}
	if strings.Contains(output, "hook:example") {
		t.Error("Go output contains an unlowered directive")
	}
	mods := entriesOf(t, opts.Root)
	for _, tc := range []struct {
		page  string
		live  bool
		hooks bool
	}{
		{"Page", false, false},
		{"LivePage", true, false},
		{"HookPage", true, true},
	} {
		mod := mods["pages/widgets/"+tc.page]
		if mod.File == "" {
			t.Fatalf("page %s module = %#v, want one JS entry", tc.page, mod)
		}
		var hasCounter, hasLive, hasHooks bool
		for _, file := range append([]string{mod.File}, mod.Imports...) {
			src := read(t, filepath.Join(opts.Root, GenDir, "dist", filepath.FromSlash(file)))
			hasCounter = hasCounter || strings.Contains(src, "tc-widgets-counter")
			hasLive = hasLive || strings.Contains(src, "EventSource")
			hasHooks = hasHooks || strings.Contains(src, "data-tc-hook-args")
		}
		if !hasCounter || hasLive != tc.live || hasHooks != tc.hooks {
			t.Errorf("page %s: shared counter = %t, live runtime = %t, hook scanner = %t; want counter, live runtime = %t, hook scanner = %t", tc.page, hasCounter, hasLive, hasHooks, tc.live, tc.hooks)
		}
	}
}
