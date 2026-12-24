package generate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func entriesOf(t *testing.T, root string) map[string]ManifestModule {
	t.Helper()
	return readModules(t, Options{Root: root})
}

func TestClientOnlyEntriesByConvention(t *testing.T) {
	opts := testAppOpts(t)
	client := filepath.Join(opts.Root, "client")
	if err := os.MkdirAll(filepath.Join(client, "modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"app.ts":             "import './app.css';\nimport { on } from \"templatic\";\non(\"ready\", () => console.log('app-entry'));\n",
		"app.css":            ".app{color:red}\n",
		"modules/charts.ts":  "console.log('charts-module');\nexport {};\n",
		"modules/types.d.ts": "export {};\n",
	} {
		if err := os.WriteFile(filepath.Join(client, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	e := entriesOf(t, opts.Root)
	if file := e["app"].File; !regexp.MustCompile(`^app-[0-9a-f]{10}\.js$`).MatchString(file) {
		t.Errorf("app file = %q, want a hashed app bundle", file)
	}
	if css := e["app"].CSS; len(css) != 1 || !regexp.MustCompile(`^app-[0-9a-f]{10}\.css$`).MatchString(css[0]) {
		t.Errorf("modules[app].css = %v, want one hashed stylesheet", css)
	}
	for name := range e {
		if strings.HasPrefix(name, "modules/") {
			t.Errorf("unimported app module became a bundle entry: %q", name)
		}
	}
}

func TestNoClientOnlyEntriesWithoutFiles(t *testing.T) {
	opts := testAppOpts(t)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	for name := range entriesOf(t, opts.Root) {
		if name == "app" || strings.HasPrefix(name, "modules/") {
			t.Fatalf("absent app.ts must add nothing, got %q", name)
		}
	}
}
