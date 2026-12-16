package cli

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nkapatos/templatic/internal/clientruntime"
)

func TestInitRefusesNonEmptyDir(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "x"), nil, 0o644)
	var out, errb bytes.Buffer
	if c := Main([]string{"init", "-replace", "..", dir}, &out, &errb); c != 1 || !strings.Contains(errb.String(), "not empty") {
		t.Fatalf("code %d: %s", c, errb.String())
	}
	if c := Main([]string{"init", "-replace", "..", "-force", dir}, &out, &errb); c != 0 {
		t.Fatalf("force: %d %s", c, errb.String())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "x")); len(b) != 0 {
		t.Fatal("-force overwrote a file")
	}
}

func TestInitDevBuildNeedsVersionOrReplace(t *testing.T) {
	var out, errb bytes.Buffer
	if c := Main([]string{"init", filepath.Join(t.TempDir(), "app")}, &out, &errb); c != 1 || !strings.Contains(errb.String(), "-replace") {
		t.Fatalf("code %d: %s", c, errb.String())
	}
}

func TestInitScaffoldUsesAppScriptsNotMise(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	var out, errb bytes.Buffer
	if c := Main([]string{"init", "-replace", "..", dir}, &out, &errb); c != 0 {
		t.Fatalf("init: %d %s", c, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "mise.toml")); !os.IsNotExist(err) {
		t.Fatalf("scaffold must not depend on mise: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(b, &pkg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"generate", "dev", "check-ts", "check"} {
		if pkg.Scripts[name] == "" {
			t.Fatalf("package.json missing script %q: %v", name, pkg.Scripts)
		}
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(readme), "mise") {
		t.Fatalf("scaffold README mentions mise:\n%s", readme)
	}
}

func TestInitPinsClientDeps(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	var out, errb bytes.Buffer
	if c := Main([]string{"init", "-replace", "..", dir}, &out, &errb); c != 0 {
		t.Fatalf("init: %d %s", c, errb.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(b, &pkg); err != nil {
		t.Fatal(err)
	}
	want := clientruntime.TestedVersions()
	if len(pkg.Dependencies) != len(want) {
		t.Fatalf("dependencies %v, want %v", pkg.Dependencies, want)
	}
	for name, v := range want {
		if pkg.Dependencies[name] != v {
			t.Fatalf("dependencies %v, want %v", pkg.Dependencies, want)
		}
	}
}
