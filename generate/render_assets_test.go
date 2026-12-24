package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageBundlesRenderersOfNestedRegionsAndCollections(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(opts.Root, filepath.FromSlash(name)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("main.go", `package main

import (
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"
	"testdata.example/templatic-app/widgets"
)

func main() {
	w := live.NewWorld()
	feed := live.NewCollection(w, "feed", widgets.Item.Key).Renders(widgets.Row).Elements("ul", "li")
	_ = live.NewCollection(w, "unused", widgets.Item.Key).Renders(widgets.Unused)
	_ = templc.Handler(widgets.Page(feed))
	_ = templc.Handler(widgets.StaticPage())
}
`)
	write("widgets/page.templc", `package widgets

import "github.com/nkapatos/templatic/live"

type Item struct { ID string }

func (i Item) Key() string { return i.ID }

var outer = live.DeclareSessionRegion[int]("outer")
var inner = live.NewWorld().Region("inner", Swapped)

func init() { outer.Renders(RegionBody) }

templc Page(feed *live.Collection[Item]) {
	@Frame(feed)
}

templc StaticPage() {
	<p>Static</p>
}

templc Frame(feed *live.Collection[Item]) {
	<section>
		@outer.Render(0)
		@Items(feed)
	</section>
}

templc RegionBody(n int) {
	@inner
}

templc Items(feed *live.Collection[Item]) {
	@feed
}

templc Swapped() {
	<button on:click="run">swap</button>
	<script>
		const run = () => console.log("swapped");
	</script>
}

templc Row(item Item) {
	<button on:click="run">row</button>
	<script>
		const run = () => console.log("row");
	</script>
}

templc Unused(item Item) {
	<button on:click="run">unused</button>
	<script>
		const run = () => console.log("unused");
	</script>
}
`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(opts.Root, GenDir, "pages", "widgets")
	entry := read(t, filepath.Join(dir, "Page.ts"))
	for _, dependent := range []string{"Swapped", "Row", "startLive()"} {
		if !strings.Contains(entry, dependent) {
			t.Errorf("page entry missing %s:\n%s", dependent, entry)
		}
	}
	if strings.Contains(entry, "Unused") {
		t.Errorf("page entry includes the renderer of a different collection:\n%s", entry)
	}
	manifest := readModules(t, opts)
	if file := manifest["pages/widgets/StaticPage"].File; file != "" {
		t.Errorf("static page unexpectedly has a script: %s", file)
	}
}
