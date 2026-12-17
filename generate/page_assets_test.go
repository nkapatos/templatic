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
	for _, f := range []string{"card.templ", "chart.templ", "regions.templ", "cells.go"} {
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
	write("widgets/page.templ", `package widgets

import (
	"strconv"
	"github.com/nkapatos/templatic"
)

type Props struct {
	Count int `+"`json:\"count\"`"+`
}

templ Page() {
	<!DOCTYPE html>
	<html>
		<head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})</head>
		<body>@Counter(Props{Count: 1})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</body>
	</html>
}

templ Counter(props Props) {
	<div class="counter">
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
	goOut := read(t, filepath.Join(opts.Root, "widgets", "page_templ.go"))
	if strings.Contains(goOut, "root.dataset") || strings.Contains(goOut, "color: red") {
		t.Fatal("component script/style leaked into generated Go")
	}
	if !strings.Contains(goOut, `data-tc-component=\"widgets/Counter\"`) {
		t.Fatalf("component root marker missing from SSR markup:\n%s", goOut)
	}
	comp := read(t, filepath.Join(opts.Root, ".templatic", "components", "widgets_Counter.ts"))
	if !strings.Contains(comp, `defineComponent("widgets/Counter"`) || !strings.Contains(comp, "../runtime/components") {
		t.Fatalf("component module wrong:\n%s", comp)
	}
	if !strings.Contains(comp, "mounted(root: HTMLElement, props: Props | null)") {
		t.Fatalf("component props not typed:\n%s", comp)
	}
	page := read(t, filepath.Join(opts.Root, ".templatic", "pages", "widgets", "Page.ts"))
	if strings.Contains(page, "boot.ts") {
		t.Fatalf("static page must not import the full boot runtime:\n%s", page)
	}
	if !strings.Contains(page, "runtime/components") || !strings.Contains(page, "widgets_Counter.ts") {
		t.Fatalf("page entry wrong:\n%s", page)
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
