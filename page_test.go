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
			"app": {File: "app-4444444444.js", CSS: []string{"app-5555555555.css"}},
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
	if strings.Contains(got, `app-5555555555.css`) || strings.Contains(got, `app-4444444444.js`) {
		t.Fatalf("the separate app entry must not be linked implicitly: %s", got)
	}
	if strings.Count(got, "runtime-AAAAAAAA") != 1 {
		t.Fatalf("shared runtime chunk must be preloaded once: %s", got)
	}
}
