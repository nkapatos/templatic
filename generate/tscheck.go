package generate

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// validateGeneratedClient type-checks the generated client modules with the
// app's TypeScript compiler when the generator produced standard components or
// pages.
func validateGeneratedClient(opts Options, p *prepared) error {
	if len(p.client) == 0 && len(p.pages) == 0 {
		return nil
	}
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return err
	}
	genDir := filepath.Join(root, GenDir)
	var files []string
	add := func(genRel string) {
		rel := strings.TrimPrefix(filepath.ToSlash(genRel), GenDir+"/")
		files = append(files, "./"+rel)
	}
	add(GenDir + "/runtime/assets.d.ts")
	add(GenDir + "/runtime/css.d.ts")
	for _, cc := range p.client {
		add(cc.ScriptFile)
		if cc.TypesFile != "" {
			add(cc.TypesFile)
		}
	}
	for _, ps := range p.pages {
		add(ps.file)
	}
	slices.Sort(files)
	files = slices.Compact(files)
	cfg := struct {
		Extends         string `json:"extends"`
		CompilerOptions struct {
			Target                  string   `json:"target"`
			Module                  string   `json:"module"`
			ModuleResolution        string   `json:"moduleResolution"`
			Lib                     []string `json:"lib"`
			Strict                  bool     `json:"strict"`
			NoEmit                  bool     `json:"noEmit"`
			SkipLibCheck            bool     `json:"skipLibCheck"`
			UseDefineForClassFields bool     `json:"useDefineForClassFields"`
		} `json:"compilerOptions"`
		Files []string `json:"files"`
	}{Extends: "./tsconfig.json", Files: files}
	cfg.CompilerOptions.Target = "ES2022"
	cfg.CompilerOptions.Module = "ESNext"
	cfg.CompilerOptions.ModuleResolution = "bundler"
	cfg.CompilerOptions.Lib = []string{"ES2022", "DOM", "DOM.Iterable"}
	cfg.CompilerOptions.Strict = true
	cfg.CompilerOptions.NoEmit = true
	cfg.CompilerOptions.SkipLibCheck = true

	cfgPath := filepath.Join(genDir, "tsconfig.check.json")
	data, err := json.Marshal(cfg, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	if err := writeAtomic(cfgPath, append(data, '\n')); err != nil {
		return err
	}
	defer os.Remove(cfgPath)

	bin, args, err := findTypeScript(root)
	if err != nil {
		return err
	}
	args = append(args, "--noEmit", "-p", cfgPath)
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("generate: TypeScript validation failed:\n%s", msg)
	}
	return nil
}

// findTypeScript finds the app's TypeScript compiler: the TypeScript 7 native
// platform binary first, then the Node tsc wrapper.
func findTypeScript(root string) (string, []string, error) {
	if plat, ok := tsPlatform(); ok {
		for dir := root; ; dir = filepath.Dir(dir) {
			base := filepath.Join(dir, "node_modules", "@typescript", "typescript-"+plat, "lib")
			for _, name := range []string{"tsc", "tsc.exe"} {
				cand := filepath.Join(base, name)
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					return cand, nil, nil
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	if node, err := exec.LookPath("node"); err == nil {
		for dir := root; ; dir = filepath.Dir(dir) {
			tsc := filepath.Join(dir, "node_modules", "typescript", "bin", "tsc")
			if st, err := os.Stat(tsc); err == nil && !st.IsDir() {
				return node, []string{tsc}, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	return "", nil, fmt.Errorf("generate: TypeScript validation needs the TypeScript compiler; install it with `npm install --save-dev typescript@7.0.2`")
}

func tsPlatform() (string, bool) {
	osName := runtime.GOOS
	arch := runtime.GOARCH
	switch osName {
	case "windows":
		osName = "win32"
	case "darwin":
		// same name
	case "linux":
		// same name
	default:
		return "", false
	}
	switch arch {
	case "amd64":
		arch = "x64"
	case "arm64":
		// same
	case "386":
		arch = "ia32"
	case "arm":
		// same
	case "ppc64le":
		arch = "ppc64"
	case "riscv64":
		// same
	case "s390x":
		// same
	default:
		return "", false
	}
	return osName + "-" + arch, true
}
