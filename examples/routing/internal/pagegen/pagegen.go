// Package pagegen is the example's build plugin: it discovers client/pages/*.ts
// and adds a generated entry per page module that registers the authored
// module's lifecycle hooks with the shared runtime registry.
package pagegen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nkapatos/templatic/generate"
)

type plugin struct{}

// New returns the example page-module generator plugin.
func New() generate.Plugin { return plugin{} }

// Name returns the plugin name.
func (plugin) Name() string { return "page-modules" }

// Setup hangs the page module entry generation on the build's entry table.
func (plugin) Setup(b *generate.Builder) error {
	b.OnEntries(func(e *generate.Entries) error {
		srcDir := filepath.Join(e.Root, "client", "pages")
		entries, err := os.ReadDir(srcDir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		outDir := filepath.Join(e.Root, ".templatic", "pages")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		registry := filepath.ToSlash(filepath.Join("client", "shared", "registry"))
		for _, ent := range entries {
			if ent.IsDir() || strings.HasSuffix(ent.Name(), ".d.ts") || !strings.HasSuffix(ent.Name(), ".ts") {
				continue
			}
			name := strings.TrimSuffix(ent.Name(), ".ts")
			wrapper := filepath.Join(outDir, name+".ts")
			body := fmt.Sprintf(`// @tc-generated: generated page entry; edit client/pages/%s.ts instead.
import * as mod from "../../%s";
import { registerPage } from "../../%s";

registerPage(%q, mod as { init?: (root: ParentNode) => void | Promise<void>; destroy?: (root: ParentNode) => void });
`, name, filepath.ToSlash(filepath.Join("client", "pages", name)), registry, name)
			if err := os.WriteFile(wrapper, []byte(body), 0o644); err != nil {
				return err
			}
			e.Add("pages/"+name, wrapper)
		}
		return nil
	})
	return nil
}
