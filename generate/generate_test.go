package generate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/nkapatos/templatic/internal/testapp"
)

func runApp(t *testing.T) (Options, *Summary) {
	t.Helper()
	opts := testAppOpts(t)
	s, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	return opts, s
}

func testAppOpts(t *testing.T) Options {
	t.Helper()
	root := t.TempDir()
	testapp.Copy(t, root)
	return Options{Root: root}
}

func setCardScript(t *testing.T, opts Options, body string) {
	t.Helper()
	path := filepath.Join(opts.Root, "widgets", "card.templc")
	src := read(t, path)
	start := strings.Index(src, "<script>")
	end := strings.Index(src, "</script>")
	if start < 0 || end < start {
		t.Fatal("fixture component has no script block")
	}
	out := src[:start] + "<script>\n" + body + "\n\t</script>" + src[end+len("</script>"):]
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRunEmitsGoForAllTemplFiles(t *testing.T) {
	_, s := runApp(t)
	var sawCard, sawPlain bool
	for _, emitted := range s.Emitted {
		switch emitted {
		case "widgets/card_templc.go":
			sawCard = true
		case "widgets/plain_templ.go":
			sawPlain = true
		}
	}
	if !sawCard || !sawPlain {
		t.Fatalf("missing emissions: %v", s.Emitted)
	}
}

func TestTakeoverStripsScriptAndStyleFromEmittedGo(t *testing.T) {
	opts, _ := runApp(t)
	goFile := read(t, filepath.Join(opts.Root, "widgets", "card_templc.go"))
	if strings.Contains(goFile, "mounted") {
		t.Fatal("SFC script leaked into emitted Go")
	}
	if strings.Contains(goFile, "royalblue") {
		t.Fatal("SFC style leaked into emitted Go")
	}
	if !strings.Contains(goFile, "card") {
		t.Fatal("component markup missing from emitted Go")
	}
	plainGo := read(t, filepath.Join(opts.Root, "widgets", "plain_templ.go"))
	if !strings.Contains(plainGo, "Plain") {
		t.Fatal("plain pass-through emission missing component")
	}
}

func TestPropsTypesGeneratedFromGoStructs(t *testing.T) {
	opts, _ := runApp(t)
	types := read(t, filepath.Join(opts.Root, ".templatic", "components", "widgets_UserCard.types.ts"))
	for _, want := range []string{
		"export interface ClientProps {",
		"name: string;",
		"count: number;",
		"ratio: number;",
		`inner: Address;`,
		"tags: string[];",
		"Record<string, Address>;",
		"when: string;",
		"export interface Address {",
		"zip: number;",
	} {
		if !strings.Contains(types, want) {
			t.Fatalf("types file missing %q:\n%s", want, types)
		}
	}
	if strings.Contains(types, "Ignored") || strings.Contains(types, "ignored") {
		t.Fatal("json:\"-\" field not skipped")
	}
	if strings.Contains(types, "anon") {
		t.Fatal("unexported field not skipped")
	}
}

func TestBundleSplitsAndManifests(t *testing.T) {
	opts, s := runApp(t)
	if s.Manifest == "" || len(s.Bundle) == 0 {
		t.Fatal("bundle did not run")
	}
	mods := readModules(t, opts)
	page := mods["pages/widgets/Page"]
	if page.File == "" || len(page.CSS) != 1 {
		t.Fatalf("page module = %#v, want one JS and one CSS", page)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, ".templatic", "dist", filepath.FromSlash(page.File))); err != nil {
		t.Fatalf("page chunk %s not on disk: %v", page.File, err)
	}
	if css := read(t, filepath.Join(opts.Root, ".templatic", "dist", filepath.FromSlash(page.CSS[0]))); !strings.Contains(css, ".card") {
		t.Fatalf("dist css chunk missing the component style: %s", css[:min(len(css), 200)])
	}
	bundle := mustPageBundle(t, opts)
	if strings.Contains(bundle, "treeshake-me-out") {
		t.Fatal("unused export not tree-shaken from page bundle")
	}
	if !strings.Contains(bundle, `console.log("helper"`) {
		t.Fatal("used helper missing from page bundle")
	}
}

func TestEntryLayoutPinned(t *testing.T) {
	opts, _ := runApp(t)
	if _, err := os.Stat(filepath.Join(distOf(opts), "boot.js")); !os.IsNotExist(err) {
		t.Fatalf("fallback boot shim must not be generated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, ".templatic", "dist", "tc")); err == nil {
		t.Fatal("dist/tc leaked — entry outputs must not mirror the client tree")
	}
	mods := readModules(t, opts)
	url := mods["pages/widgets/Page"].File
	if !regexp.MustCompile(`^pages/widgets/Page-[0-9a-f]{10}\.js$`).MatchString(url) {
		t.Fatalf("page manifest url %q is not content-addressed", url)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, ".templatic", "dist", filepath.FromSlash(url))); err != nil {
		t.Fatalf("page entry not on disk at %s: %v", url, err)
	}
}

func TestSharedChunksDeDuplicate(t *testing.T) {
	opts, _ := runApp(t)
	// The module's implementation string is the signal, not the identifier.
	var definitions int
	found := 0
	err := filepath.Walk(filepath.Join(opts.Root, ".templatic", "dist"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".js") {
			return err
		}
		data := read(t, p)
		if strings.Contains(data, "application/tc-props") {
			definitons := strings.Count(data, "querySelector")
			definitions++
			found += definitons
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if definitions != 1 || found == 0 {
		t.Fatalf("props module defined in %d file(s); want exactly 1 shared chunk", definitions)
	}
}

func TestDefinesReachTheBuild(t *testing.T) {
	opts := testAppOpts(t)
	opts.Defines = map[string]string{
		"__TC_TEST_FLAG__": `"defined-value"`,
	}
	setCardScript(t, opts, `// @ts-ignore
		onMount((el) => { el.dataset.flag = __TC_TEST_FLAG__; })`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	chunk := mustPageBundle(t, opts)
	if !strings.Contains(chunk, "defined-value") {
		t.Fatalf("define not applied to the bundle: %s", chunk[:min(len(chunk), 300)])
	}
	if strings.Contains(chunk, "__TC_TEST_FLAG__") {
		t.Fatal("define identifier survived in the bundle (it was not replaced)")
	}
}

func TestGoPluginOnLoadAndOnResolve(t *testing.T) {
	opts := testAppOpts(t)
	opts.ESBuildPlugins = []api.Plugin{{
		Name: "tc-test-virtual",
		Setup: func(b api.PluginBuild) {
			b.OnResolve(api.OnResolveOptions{Filter: `^virtual:greeting$`},
				func(api.OnResolveArgs) (api.OnResolveResult, error) {
					return api.OnResolveResult{Path: "virtual:greeting", Namespace: "tcvirtual"}, nil
				})
			b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "tcvirtual"},
				func(api.OnLoadArgs) (api.OnLoadResult, error) {
					contents := `export const greeting = "hello-from-plugin";`
					return api.OnLoadResult{Contents: &contents, Loader: api.LoaderTS}, nil
				})
		},
	}}
	setCardScript(t, opts, `// @ts-ignore
		import { greeting } from "virtual:greeting";
		onMount((el) => { el.dataset.greeting = greeting; })`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	chunk := mustPageBundle(t, opts)
	if !strings.Contains(chunk, "hello-from-plugin") {
		t.Fatalf("plugin-provided virtual module missing from the bundle: %s", chunk[:min(len(chunk), 300)])
	}
}

func TestFixtureStaysPluginFree(t *testing.T) {
	if _, err := Run(testAppOpts(t)); err != nil {
		t.Fatalf("pristine fixture must build without extensions: %v", err)
	}
}

func TestBuildMutatorRunsLast(t *testing.T) {
	opts := testAppOpts(t)
	opts.Build = func(bo *api.BuildOptions) {
		if !bo.Splitting {
			t.Error("mutator must see templatic's own settings")
		}
		if bo.Plugins == nil && opts.ESBuildPlugins == nil {
		}
		bo.Banner = map[string]string{"js": "/* tc-banner */"}
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	page := read(t, filepath.Join(distOf(opts), pageBundleName(t, opts)))
	if !strings.Contains(page, "tc-banner") {
		t.Fatal("Build mutator did not reach the build (banner missing)")
	}
}

func mustPageBundle(t *testing.T, opts Options) string {
	t.Helper()
	var sb strings.Builder
	err := filepath.WalkDir(distOf(opts), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return err
		}
		sb.WriteString(read(t, p))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func pageBundleName(t *testing.T, opts Options) string {
	t.Helper()
	name := readModules(t, opts)["pages/widgets/Page"].File
	if name == "" {
		t.Fatal("manifest is missing the page script")
	}
	return name
}

func TestGenGoPrunesImportsAndRemovesStale(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x_tc.go")
	templGo := []byte("package w\nimport (\n\t\"fmt\"\n\tst \"example/store\"\n)\n")
	if _, _, err := writeGenGo(path, templGo, []string{"func A(l st.Link) templ.Component { return templatic.ComponentProps(\"a-b\", l) }\n"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	if strings.Contains(got, `"fmt"`) || !strings.Contains(got, `st "example/store"`) {
		t.Fatal(got)
	}
	if _, _, err := writeGenGo(path, templGo, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("stale generated file kept")
	}
}

func TestClientDepsChecked(t *testing.T) {
	withNavigation := func(t *testing.T) Options {
		t.Helper()
		opts := testAppOpts(t)
		p := filepath.Join(opts.Root, "widgets", "page.templc")
		writeFile(t, p, strings.Replace(read(t, p), "<body>", `<body><a href="/" navigate:to="main">Home</a><main id="main"></main>`, 1))
		return opts
	}
	setVersion := func(t *testing.T, opts Options, pkg, version string) {
		t.Helper()
		p := filepath.Join(opts.Root, "node_modules", pkg, "package.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(`{"name":"`+pkg+`","version":"`+version+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("in range but not tested", func(t *testing.T) {
		opts := withNavigation(t)
		setVersion(t, opts, "idiomorph", "0.8.5")
		if _, err := Run(opts); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("out of range", func(t *testing.T) {
		opts := withNavigation(t)
		setVersion(t, opts, "idiomorph", "0.9.0")
		_, err := Run(opts)
		for _, want := range []string{
			"idiomorph 0.9.0 is installed (",
			"), templatic needs ~0.8.0 (tested with 0.8.0)",
			"run: npm install --save-exact idiomorph@0.8.0",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		}
	})
	t.Run("unparseable version", func(t *testing.T) {
		opts := withNavigation(t)
		setVersion(t, opts, "idiomorph", "latest")
		_, err := Run(opts)
		if err == nil || !strings.Contains(err.Error(), "idiomorph latest is installed") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		opts := withNavigation(t)
		if err := os.RemoveAll(filepath.Join(opts.Root, "node_modules", "idiomorph")); err != nil {
			t.Fatal(err)
		}
		_, err := Run(opts)
		for _, want := range []string{
			"idiomorph is not installed (templatic needs ~0.8.0, tested with 0.8.0)",
			"run: npm install --save-exact idiomorph@0.8.0",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		}
	})
}

func TestSatisfies(t *testing.T) {
	cases := []struct {
		rng, version string
		want         bool
	}{
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
		{"^1.2.3", "1.2.3", true},
		{"^1.2.3", "1.9.0", true},
		{"^1.2.3", "1.2.2", false},
		{"^1.2.3", "2.0.0", false},
		{"^1.2.3", "0.9.0", false},
		{"^0.2.3", "0.2.3", true},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"^0.2.3", "0.2.2", false},
		{"^0.0.3", "0.0.3", true},
		{"^0.0.3", "0.0.4", false},
		{"^0.0.3", "0.0.2", false},
		{"~1.2.3", "1.2.3", true},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"~1.2.3", "1.2.2", false},
		{"~0.8.0", "0.8.5", true},
		{"~0.8.0", "0.9.0", false},
		{"^3.3.3", "3.3.3-beta.1", false},
		{"^3.3.3", "3.4.0-rc.1", false},
		{"1.2.3", "1.2.3-beta.1", false},
		{"^3.3.3", "3.4.0+build.5", true},
		{"^3.3.3", "3.3.2+build.5", false},
		{"^3.3.3", "latest", false},
		{"^3.3.3", "", false},
	}
	for _, c := range cases {
		got, err := satisfies(c.rng, c.version)
		if err != nil {
			t.Fatalf("satisfies(%q, %q): %v", c.rng, c.version, err)
		}
		if got != c.want {
			t.Errorf("satisfies(%q, %q) = %v, want %v", c.rng, c.version, got, c.want)
		}
	}
	for _, rng := range []string{"", "*", "1.x", ">=1.2.3", "^1.2", "~1", "1.2.3 - 2.0.0", "^1.2.3 || ^2.0.0", "latest", "^1.2.3-beta.1", "^01.2.3"} {
		if _, err := satisfies(rng, "1.2.3"); err == nil || !strings.Contains(err.Error(), "templatic bug") {
			t.Errorf("satisfies(%q): want unsupported-range error, got %v", rng, err)
		}
	}
}

func TestClientDepsAliasSkipsCheck(t *testing.T) {
	opts := testAppOpts(t)
	if err := os.WriteFile(filepath.Join(opts.Root, "node_modules", "idiomorph", "package.json"), []byte(`{"name":"idiomorph","version":"9.9.9"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts.Alias = map[string]string{"idiomorph": "./node_modules/idiomorph/index.js"}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
}

func TestTakeoverLeavesDataScriptsInTheMarkup(t *testing.T) {
	opts := testAppOpts(t)
	opts.SkipBundle = true
	path := filepath.Join(opts.Root, "widgets", "card.templc")
	src := strings.Replace(read(t, path), "\t<style>", "\t<script type=\"application/json\" id=\"card-data\">{\"seed\":41}</script>\n\t<style>", 1)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	if goFile := read(t, filepath.Join(opts.Root, "widgets", "card_templc.go")); !strings.Contains(goFile, "application/json") {
		t.Fatal("data script dropped from the markup")
	}
	comp := read(t, filepath.Join(opts.Root, ".templatic", "components", "widgets_UserCard.ts"))
	if strings.Contains(comp, "seed") {
		t.Fatal("data script consumed as component TS")
	}
	if !strings.Contains(comp, "mounted") {
		t.Fatal("the component's own script is lost")
	}
}
