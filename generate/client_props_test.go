package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientPropsProjection(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	write := func(rel, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(opts.Root, filepath.FromSlash(rel)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const source = `package widgets

import "github.com/nkapatos/templatic/live"

type Summary struct { Message string }

type BadSummary struct { Callback func() }

templc Panel(region *live.Region, pulse, idle *live.Cell[int], message string) {
	{{ summary := Summary{Message: message} }}
	<section client:props={ summary }>
		@region
	</section>
	<script>
		onMount((root) => root.setAttribute("title", props?.Message ?? ""));
	</script>
}
`
	write("widgets/page.templc", source)
	write("main.go", `package main
import (
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"
	"testdata.example/templatic-app/widgets"
)
func main() {
	w := live.NewWorld()
	pulse := live.NewCell(w, "panel.pulse", 7)
	idle := live.NewCell(w, "panel.idle", 9)
	_ = templc.Handler(widgets.Panel(nil, pulse, idle, "ready"))
}
`)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	goSrc := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	if !strings.Contains(goSrc, `templruntime.ClientProps("widgets/Panel", (summary))`) || strings.Contains(goSrc, `tcPropsPanel(`) {
		t.Fatalf("Go output does not render only the declared payload:\n%s", goSrc)
	}
	base := filepath.Join(opts.Root, GenDir, "components", "widgets_Panel")
	ts := read(t, base+".types.ts")
	if !strings.Contains(ts, "Message: string;") || strings.Contains(ts, "region") || strings.Contains(ts, "idle") {
		t.Fatalf("unexpected projected type:\n%s", ts)
	}
	client := read(t, base+".ts")
	if strings.Contains(client, "readLiveProps") || !strings.Contains(client, "readProps<__ClientProps>") {
		t.Fatalf("unexpected projected client:\n%s", client)
	}
	t.Run("with a script-only cell", func(t *testing.T) {
		mixed := strings.Replace(source, `{{ summary := Summary{Message: message} }}`, `{{ summary := Summary{Message: message}; feed := pulse }}`, 1)
		mixed = strings.Replace(mixed, `client:props={ summary }`, `client:props={ summary } client:cell:pulse={ feed }`, 1)
		mixed = strings.Replace(mixed, `props?.Message ?? ""`, "`${props?.Message}: ${pulse.value.toFixed(0)}`", 1)
		write("widgets/page.templc", mixed)
		if _, err := Run(opts); err != nil {
			t.Fatal(err)
		}
		ts := read(t, base+".types.ts")
		if !strings.Contains(ts, "Message: string;") || strings.Contains(ts, "pulse") || strings.Contains(ts, "idle") {
			t.Fatalf("cell bindings must not change the snapshot shape:\n%s", ts)
		}
		client := read(t, base+".ts")
		if !strings.Contains(client, `const pulse = componentCell<number>(this, "pulse")`) || strings.Contains(client, "const idle =") || strings.Contains(client, "readLiveProps") {
			t.Fatalf("want a generated signal for the script-read pulse, but not the unused idle cell:\n%s", client)
		}
	})
	t.Run("without a declaration", func(t *testing.T) {
		plain := strings.Replace(source, `{{ summary := Summary{Message: message} }}`, "", 1)
		plain = strings.Replace(plain, ` client:props={ summary }`, "", 1)
		plain = strings.Replace(plain, `message string`, `props string`, 1)
		plain = strings.Replace(plain, `@region`, `{ props }`, 1)
		plain = strings.Replace(plain, `props?.Message ?? ""`, `"local"`, 1)
		write("widgets/page.templc", plain)
		if _, err := Run(opts); err != nil {
			t.Fatal(err)
		}
		goOut := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
		client := read(t, base+".ts")
		page := read(t, filepath.Join(opts.Root, GenDir, "pages", "widgets", "Panel.ts"))
		if strings.Contains(goOut, "ClientProps(") || strings.Contains(goOut, "ClientCell(") ||
			strings.Contains(client, "readProps") || strings.Contains(client, "component-cells") || strings.Contains(page, "startLive") {
			t.Fatalf("ordinary Go parameters leaked into generated client code:\n%s\n%s\n%s", goOut, client, page)
		}
	})
	for _, tc := range []struct{ expr, want string }{
		{"region", "requires a Go struct"},
		{"BadSummary{}", "cannot derive JSON types"},
		{"struct{ Region *live.Region }{region}", "struct has no exported JSON fields"},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			body := strings.Replace(source, `{{ summary := Summary{Message: message} }}`, "", 1)
			write("widgets/page.templc", strings.Replace(body, `client:props={ summary }`, `client:props={ `+tc.expr+` }`, 1))
			if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "client:props") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("generate: %v; want client:props diagnostic containing %q", err, tc.want)
			}
		})
	}
}
