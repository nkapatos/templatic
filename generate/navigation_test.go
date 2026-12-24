package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGETNavigationAddsOnlyNavigationToUsingPage(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	if err := os.Remove(filepath.Join(opts.Root, "node_modules", "lit")); err != nil {
		t.Fatal(err)
	}
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(opts.Root, filepath.FromSlash(name)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const source = `package widgets

templc Page() {
	@Results()
}

templc Results() {
	<section id="results">
		<a href="/?q=go" navigate:to="results">Go</a>
		<form method="get" action="/" navigate:to="results">
			<input name="q"/>
			<button>Search</button>
		</form>
	</section>
}

templc Static() {
	<a href="/?q=go">Go</a>
}
`
	write("widgets/page.templc", source)
	write("main.go", `package main
import (
	"github.com/nkapatos/templatic/templc"
	"testdata.example/templatic-app/widgets"
)
func main() {
	_ = templc.Handler(widgets.Page())
	_ = templc.Handler(widgets.Static())
}
`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	output := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	for _, s := range []string{"data-tc-navigate", "href=", "action=", "method="} {
		if !strings.Contains(output, s) {
			t.Errorf("Go output missing %s", s)
		}
	}
	if strings.Contains(output, "navigate:to") || strings.Contains(output, "data-tc-ref") {
		t.Fatal("navigation must lower without introducing a component instance")
	}
	entry := read(t, filepath.Join(opts.Root, GenDir, "pages", "widgets", "Page.ts"))
	if !strings.Contains(entry, "wireNavigation();") || strings.Contains(entry, "startLive") {
		t.Fatalf("GET navigation should not start the live runtime:\n%s", entry)
	}
	if readModules(t, opts)["pages/widgets/Static"].File != "" {
		t.Fatal("ordinary anchors must not add JS to a static page")
	}
	if _, err := os.Stat(filepath.Join(opts.Root, GenDir, "runtime", "component-element.ts")); !os.IsNotExist(err) {
		t.Fatalf("no scripted components should mean no Lit lifecycle module, stat returned %v", err)
	}
	for _, source := range []string{
		strings.Replace(source, `method="get"`, `method="post"`, 1),
		strings.Replace(source, `navigate:to="results"`, `navigate:to="#results"`, 1),
	} {
		write("widgets/page.templc", source)
		if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "navigate:to") {
			t.Errorf("invalid navigation diagnostic: %v", err)
		}
	}
}
