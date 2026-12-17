package templatic_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/nkapatos/templatic"
)

func pageManifest() *templatic.Manifest {
	return &templatic.Manifest{
		Version: 2,
		Modules: map[string]templatic.ManifestModule{
			"boot": {File: "boot-1111111111.js", Imports: []string{"chunks/runtime-AAAAAAAA.js"}},
			"app":  {File: "app-4444444444.js", CSS: []string{"app-5555555555.css"}},
			"pages/home": {
				File:    "pages/home-2222222222.js",
				CSS:     []string{"pages/home-3333333333.css"},
				Imports: []string{"chunks/runtime-AAAAAAAA.js"},
			},
		},
	}
}

func TestPageHeadLinksAndPreloadsItsOwnEntry(t *testing.T) {
	ctx := templatic.UsePage(context.Background(), "home")
	var buf bytes.Buffer
	if err := templatic.Head(templatic.HeadOptions{Assets: "/_templatic", Manifest: pageManifest()}).Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{
		`<link rel="stylesheet" href="/_templatic/pages/home-3333333333.css">`,
		`<link rel="modulepreload" href="/_templatic/pages/home-2222222222.js">`,
		`<link rel="modulepreload" href="/_templatic/chunks/runtime-AAAAAAAA.js">`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, `href="/_templatic/boot-1111111111.js"`) || strings.Contains(got, `app-5555555555.css`) || strings.Contains(got, `app-4444444444.js`) {
		t.Fatalf("boot and the separate app entry must not be linked for a page entry: %s", got)
	}
	if strings.Count(got, "runtime-AAAAAAAA") != 1 {
		t.Fatalf("shared runtime chunk must be preloaded once: %s", got)
	}
}

func TestPageBootLoadsPageEntryInsteadOfBoot(t *testing.T) {
	ctx := templatic.UsePage(context.Background(), "home")
	var buf bytes.Buffer
	if err := templatic.Boot(templatic.BootOptions{Assets: "/_templatic", Manifest: pageManifest()}).Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `<script type="module" src="/_templatic/pages/home-2222222222.js"></script>`) {
		t.Fatalf("page entry script missing: %s", got)
	}
	if strings.Contains(got, `src="/_templatic/boot-`) {
		t.Fatalf("boot entry must not load when the page entry does: %s", got)
	}
	if !strings.Contains(got, `<script type="application/tc-config">`) {
		t.Fatalf("config script missing: %s", got)
	}
	if strings.Contains(got, `"app":`) {
		t.Fatalf("page entry already imported the app entry; it must not be in the runtime manifest: %s", got)
	}
}
