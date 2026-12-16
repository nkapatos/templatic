package ui

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"strings"
	"testing"

	templruntime "github.com/a-h/templ/runtime"
)

func TestHookAttributesEscape(t *testing.T) {
	attrs := Hook("tooltip", map[string]string{"text": `"><script>x</script>`})
	if attrs["data-tc-hook"] != "tooltip" {
		t.Fatalf("name: %v", attrs)
	}
	var buf bytes.Buffer
	if err := templruntime.RenderAttributes(context.Background(), &buf, &bytes.Buffer{}, "div", attrs); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "<script>") || strings.Contains(out, `"><`) {
		t.Fatalf("args not attribute-escaped: %s", out)
	}
	if !strings.Contains(out, `data-tc-hook-args="{&#34;text&#34;:`) {
		t.Fatalf("args missing: %s", out)
	}
	if _, ok := Hook("autosize", nil)["data-tc-hook-args"]; ok {
		t.Fatal("nil args must omit data-tc-hook-args")
	}
}

func TestHookNameGrammar(t *testing.T) {
	for _, bad := range []string{"", "has space", `q"uote`, "a/b"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Hook(%q) did not panic", bad)
				}
			}()
			Hook(bad, nil)
		}()
	}
}

func TestHooksMultiAttributes(t *testing.T) {
	attrs := Hooks(
		HookSpec{Name: "autosize"},
		HookSpec{Name: "composer-enter", Args: map[string]bool{"submit": true}},
		HookSpec{Name: "tip", Args: map[string]string{"text": "hi"}},
	)
	if attrs["data-tc-hook"] != "autosize composer-enter tip" {
		t.Fatalf("names: %v", attrs)
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(attrs["data-tc-hook-args"].(string)), &args); err != nil {
		t.Fatal(err)
	}
	if _, ok := args["autosize"]; ok {
		t.Fatalf("nil args must be omitted: %v", args)
	}
	if got := args["composer-enter"].(map[string]any)["submit"]; got != true {
		t.Fatalf("composer-enter args: %v", args)
	}
	if got := args["tip"].(map[string]any)["text"]; got != "hi" {
		t.Fatalf("tip args: %v", args)
	}
}

func TestHooksSingleKeepsLegacyShape(t *testing.T) {
	attrs := Hooks(HookSpec{Name: "tip", Args: map[string]int{"n": 1}})
	if attrs["data-tc-hook"] != "tip" || attrs["data-tc-hook-args"] != `{"n":1}` {
		t.Fatalf("single hook shape: %v", attrs)
	}
}

func TestHooksWithoutArgsOmitsArgs(t *testing.T) {
	attrs := Hooks(HookSpec{Name: "a"}, HookSpec{Name: "b"})
	if attrs["data-tc-hook"] != "a b" {
		t.Fatalf("names: %v", attrs)
	}
	if _, ok := attrs["data-tc-hook-args"]; ok {
		t.Fatalf("no args must omit data-tc-hook-args: %v", attrs)
	}
}

func TestHooksRejectsInvalidCalls(t *testing.T) {
	for _, tc := range []struct {
		name  string
		call  func()
		Panic string
	}{
		{"empty", func() { Hooks() }, "at least one"},
		{"bad name", func() { Hooks(HookSpec{Name: "a"}, HookSpec{Name: "b c"}) }, "hook name"},
		{"duplicate", func() { Hooks(HookSpec{Name: "a"}, HookSpec{Name: "a"}) }, "duplicate"},
		{"unencodable", func() { Hooks(HookSpec{Name: "a"}, HookSpec{Name: "b", Args: make(chan int)}) }, "hook b args"},
	} {
		func() {
			defer func() {
				if r := recover(); r == nil || !strings.Contains(r.(string), tc.Panic) {
					t.Errorf("%s: panic = %v, want %q", tc.name, r, tc.Panic)
				}
			}()
			tc.call()
		}()
	}
}
