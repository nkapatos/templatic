package generate

import (
	"fmt"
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
	root := t.TempDir()
	testapp.Copy(t, root)
	opts := Options{Root: root}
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
		"export interface CardProps {",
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

func TestRuntimeCopiedToClientTree(t *testing.T) {
	opts, s := runApp(t)
	for _, name := range []string{"boot.ts", "live.ts", "actions.ts", "props.ts", "tc.ts", "liveprops.ts"} {
		if _, err := os.Stat(filepath.Join(opts.Root, ".templatic", "runtime", name)); err != nil {
			t.Fatalf("runtime %s not copied: %v", name, err)
		}
	}
	if len(s.RuntimeFiles) == 0 {
		t.Fatal("summary missing runtime files")
	}
}

func TestRegionMorphPreservesMarker(t *testing.T) {
	opts, _ := runApp(t)

	// Swap payloads carry the region's inner content; morphing outerHTML would replace the marker.
	live := read(t, filepath.Join(opts.Root, ".templatic", "runtime", "live.ts"))
	if !strings.Contains(live, `morphStyle: "innerHTML"`) {
		t.Fatal("runtime live.ts must morph region children (innerHTML) to preserve the region marker")
	}
}

func TestBootPhasesAreRecorded(t *testing.T) {
	opts, _ := runApp(t)
	boot := read(t, filepath.Join(opts.Root, ".templatic", "runtime", "boot.ts"))
	if !strings.Contains(boot, "tcPhase(") {
		t.Fatal("runtime boot.ts must run boot phases through tcPhase records so degradations are visible in tcState()")
	}
	if !strings.Contains(boot, "console.error") {
		t.Fatal("runtime boot.ts must console.error phase failures — swallowed degradations are the vacuous-stuck class")
	}
}

func TestSwapMorphChainContainsFailures(t *testing.T) {
	opts, _ := runApp(t)
	live := read(t, filepath.Join(opts.Root, ".templatic", "runtime", "live.ts"))
	if !strings.Contains(live, "} catch (err) {") {
		t.Fatal("runtime live.ts must contain each event's failure (one failed morph must not poison every later swap)")
	}
	if !strings.Contains(live, "tcPhase(\"live\"") {
		t.Fatal("runtime live.ts must record a failed morph in the state record (tcPhase) so it is visible")
	}
	// The morph runtime is boot-tier: every live page can receive a swap.
	if strings.Contains(live, `import("idiomorph")`) {
		t.Fatal("runtime live.ts must import the morph runtime statically (boot-tier), not lazily on first swap")
	}
	if !strings.Contains(live, `from "idiomorph"`) {
		t.Fatal("runtime live.ts must import the morph runtime (`from \"idiomorph\"`)")
	}
}

func TestCommandResultsResolvableByClient(t *testing.T) {
	opts, _ := runApp(t)
	commands := read(t, filepath.Join(opts.Root, ".templatic", "runtime", "commands.ts"))
	if !strings.Contains(commands, `envelope.result ?? null`) {
		t.Fatal("runtime commands.ts must resolve the {result} envelope from the dispatch response")
	}
	if !strings.Contains(commands, `send(action: string, args?: unknown, opts?: SendOptions): Promise<unknown>`) {
		t.Fatal("runtime commands.ts send must expose the result payload return type (navHandled opts for the URL layer)")
	}
	if !strings.Contains(commands, `typeof envelope.url === "string"`) {
		t.Fatal("runtime commands.ts must read the {url} declaration off the dispatch envelope")
	}
	if !strings.Contains(commands, `history.pushState(pair, "", target.href)`) {
		t.Fatal("runtime commands.ts must push the server-declared URL with its replay pair")
	}
}

func TestRuntimeCopyAppliesCollectionOps(t *testing.T) {
	opts, _ := runApp(t)
	live := read(t, filepath.Join(opts.Root, ".templatic", "runtime", "live.ts"))
	if !strings.Contains(live, `case "ops":`) || !strings.Contains(live, `case "reset":`) {
		t.Fatal("runtime live.ts must handle the ops and reset event kinds")
	}
	collections := read(t, filepath.Join(opts.Root, ".templatic", "runtime", "collections.ts"))
	if !strings.Contains(collections, "export function applyOps(") {
		t.Fatal("the runtime copy must carry collections.ts")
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
	if _, err := os.Stat(filepath.Join(opts.Root, ".templatic", "dist", "boot.js")); err != nil {
		t.Fatalf("boot.js not at the dist root: %v", err)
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

func TestBootIsContentAddressedWithStableShim(t *testing.T) {
	opts, _ := runApp(t)
	dist := filepath.Join(opts.Root, ".templatic", "dist")
	boot := readModules(t, opts)["boot"].File
	if !regexp.MustCompile(`^boot-[0-9a-f]{10}\.js$`).MatchString(boot) {
		t.Fatalf("manifest boot name %q is not content-addressed", boot)
	}
	if _, err := os.Stat(filepath.Join(dist, filepath.FromSlash(boot))); err != nil {
		t.Fatalf("hashed boot bundle missing: %v", err)
	}
	shim := read(t, filepath.Join(dist, "boot.js"))
	if !strings.Contains(shim, boot) || len(shim) > 200 {
		t.Fatalf("boot.js must be a small shim importing the hashed bundle, got %q", shim)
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
	boot := read(t, filepath.Join(opts.Root, ".templatic", "dist", mustBootName(t, opts)))
	if !strings.Contains(boot, "tc-banner") {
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

func mustBootName(t *testing.T, opts Options) string {
	t.Helper()
	boot := readModules(t, opts)["boot"].File
	if boot == "" {
		t.Fatal("manifest has no boot entry")
	}
	return boot
}

func TestRebuildsKeepChunkFromTwoGenerationsBack(t *testing.T) {
	opts := testAppOpts(t)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	first := readModules(t, opts)["pages/widgets/Page"].File
	if first == "" {
		t.Fatal("manifest missing page entry")
	}
	for i := 0; i < 2; i++ {
		setCardScript(t, opts, fmt.Sprintf(`onMount((el) => { el.dataset.rev = "%d"; })`, i))
		if _, err := Run(opts); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(distOf(opts), filepath.FromSlash(first))); err != nil {
		t.Fatalf("chunk from two rebuilds ago was pruned: %v", err)
	}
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
		opts := testAppOpts(t)
		setVersion(t, opts, "idiomorph", "0.8.5")
		if _, err := Run(opts); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("out of range", func(t *testing.T) {
		opts := testAppOpts(t)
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
		opts := testAppOpts(t)
		setVersion(t, opts, "idiomorph", "latest")
		_, err := Run(opts)
		if err == nil || !strings.Contains(err.Error(), "idiomorph latest is installed") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		opts := testAppOpts(t)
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
