package templatic_test

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nkapatos/templatic"
)

var updateHead = flag.Bool("update-head", false, "rewrite head golden files")

func renderHead(t *testing.T, o templatic.HeadOptions) string {
	t.Helper()
	var buf bytes.Buffer
	if err := templatic.Head(o).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", "golden", name)
	if *updateHead {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Fatalf("%s differs (go test -update-head)\n got: %s\nwant: %s", name, got, want)
	}
}

func headManifest() *templatic.Manifest {
	return &templatic.Manifest{
		Version: 2,
		Modules: map[string]templatic.ManifestModule{
			"shared": {File: "shared-1111111111.js", Imports: []string{"chunks/a-AAAAAAAA.js", "chunks/b-BBBBBBBB.js"}},
			"app":    {File: "app-5555555555.js", CSS: []string{"app-6666666666.css"}, Imports: []string{"chunks/b-BBBBBBBB.js", "chunks/c-CCCCCCCC.js"}},
		},
		Integrity: map[string]string{
			"shared-1111111111.js": "sha384-shared",
			"chunks/b-BBBBBBBB.js": "sha384-b",
			"app-6666666666.css":   "sha384-appcss",
		},
	}
}

func TestHeadGolden(t *testing.T) {
	got := renderHead(t, templatic.HeadOptions{
		Assets:   "/_templatic/",
		Manifest: headManifest(),
		Styles:   []string{"app"},
		Modules:  []string{"shared", "app"},
	})
	golden(t, "head.html", got)
}

func TestHeadOrderAndDedupe(t *testing.T) {
	got := renderHead(t, templatic.HeadOptions{Assets: "/s", Manifest: headManifest(), Styles: []string{"app"}, Modules: []string{"shared", "app"}})
	if n := strings.Count(got, `href="/s/chunks/b-BBBBBBBB.js"`); n != 1 {
		t.Fatalf("shared chunk preloaded %d times, want once: %s", n, got)
	}
	if strings.Index(got, `rel="stylesheet"`) > strings.Index(got, `rel="modulepreload"`) {
		t.Fatalf("stylesheets must precede preloads: %s", got)
	}
	if !strings.Contains(got, `chunks/c-CCCCCCCC.js`) {
		t.Fatalf("transitive chunk missing: %s", got)
	}
}

func TestHeadWithoutManifestWritesNothing(t *testing.T) {
	if got := renderHead(t, templatic.HeadOptions{Assets: "/s", Styles: []string{"app"}}); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestHeadEscapesAttributes(t *testing.T) {
	m := &templatic.Manifest{Modules: map[string]templatic.ManifestModule{"app": {CSS: []string{`a"b<.css`}}}}
	got := renderHead(t, templatic.HeadOptions{Assets: "/s", Manifest: m, Styles: []string{"app"}})
	if strings.Contains(got, `a"b<`) || !strings.Contains(got, "a&quot;b&lt;.css") {
		t.Fatalf("not escaped: %s", got)
	}
}
