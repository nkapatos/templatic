package templatic_test

import (
	"context"
	"encoding/json/v2"
	"maps"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/nkapatos/templatic"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	return renderString(t, context.Background(), c)
}

func TestBootEmitsPageConfigAndModule(t *testing.T) {
	ctx := templatic.UsePage(context.Background(), "home")
	for _, token := range []string{"", "p.s"} {
		got := renderString(t, ctx, templatic.Boot(templatic.BootOptions{
			Live: "/live/", Assets: "/_templatic/", Manifest: pageManifest(), Token: token,
		}))
		_, config, ok := strings.Cut(got, `<script type="application/tc-config">`)
		config, module, closed := strings.Cut(config, `</script>`)
		if !ok || !closed || module != `<script type="module" src="/_templatic/pages/home-2222222222.js"></script>` {
			t.Fatalf("want config followed by the page module, got %q", got)
		}
		want := map[string]string{"stream": "/live/stream", "commands": "/live/commands"}
		if token != "" {
			want["token"] = token
		}
		var payload map[string]string
		if err := json.Unmarshal([]byte(config), &payload); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(payload, want) {
			t.Fatalf("config got %v, want %v", payload, want)
		}
	}
}

func TestUnknownAndCSSOnlyPagesDoNotLoadScripts(t *testing.T) {
	m := pageManifest()
	m.Modules["pages/style"] = templatic.ManifestModule{CSS: []string{"pages/style.css"}}
	for _, page := range []string{"", "missing", "style"} {
		ctx := templatic.UsePage(context.Background(), page)
		if got := renderString(t, ctx, templatic.Boot(templatic.BootOptions{Assets: "/a", Manifest: m})); got != "" {
			t.Fatalf("page %q emitted script markup: %s", page, got)
		}
		head := renderString(t, ctx, templatic.Head(templatic.HeadOptions{Assets: "/a", Manifest: m}))
		if page == "style" {
			if head != `<link rel="stylesheet" href="/a/pages/style.css">` {
				t.Fatalf("CSS-only page head = %q", head)
			}
		} else if head != "" {
			t.Fatalf("unknown page emitted links: %s", head)
		}
	}
}

func TestBootPrefetchEmitsSpeculationRules(t *testing.T) {
	on := render(t, templatic.Boot(templatic.BootOptions{Prefetch: true}))
	if !strings.Contains(on, `type="speculationrules"`) || !strings.Contains(on, `"eagerness":"moderate"`) {
		t.Fatalf("prefetch must emit speculation rules: %q", on)
	}
}

func TestBootKeepsScriptEndInsideTheConfigTag(t *testing.T) {
	ctx := templatic.UsePage(context.Background(), "home")
	got := renderString(t, ctx, templatic.Boot(templatic.BootOptions{
		Live: `/</script><script>alert(1)</script>`, Assets: "/a", Manifest: pageManifest(),
	}))
	if strings.Contains(got, "<script>alert(1)") || strings.Count(got, "</script>") != 2 {
		t.Fatalf("config string closed the script tag: %q", got)
	}
}
