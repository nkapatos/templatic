package ui

import (
	"encoding/json/v2"
	"strings"

	"github.com/nkapatos/templatic/templ"

	"github.com/nkapatos/templatic/internal/markup"
)

// HookSpec names a client hook and its arguments for [Hooks].
type HookSpec struct {
	Name string
	Args any
}

// Hook returns attributes marking an element for a single client hook, with
// args JSON-encoded. It panics on an invalid name or unencodable args.
func Hook(name string, args any) templ.Attributes {
	return Hooks(HookSpec{Name: name, Args: args})
}

// Hooks returns attributes marking an element for each client hook in order,
// with args keyed by hook name and omitted when nil. The runtime mounts them
// in order and destroys them in reverse. It panics on no hooks, an invalid or
// repeated name, or unencodable args.
func Hooks(hooks ...HookSpec) templ.Attributes {
	if len(hooks) == 0 {
		panic("templatic: Hooks needs at least one hook")
	}
	if len(hooks) == 1 {
		h := hooks[0]
		return hookAttrs(h.Name, h.Args)
	}
	names := make([]string, len(hooks))
	seen := make(map[string]bool, len(hooks))
	keyed := make(map[string]any, len(hooks))
	for i, h := range hooks {
		validateHookName(h.Name)
		if seen[h.Name] {
			panic("templatic: duplicate hook name: " + h.Name)
		}
		seen[h.Name] = true
		names[i] = h.Name
		if h.Args == nil {
			continue
		}
		if _, err := json.Marshal(h.Args); err != nil {
			panic("templatic: hook " + h.Name + " args: " + err.Error())
		}
		keyed[h.Name] = h.Args
	}
	attrs := templ.Attributes{"data-tc-hook": strings.Join(names, " ")}
	if len(keyed) > 0 {
		enc, err := json.Marshal(keyed)
		if err != nil {
			panic("templatic: hook args: " + err.Error())
		}
		attrs["data-tc-hook-args"] = string(enc)
	}
	return attrs
}

func hookAttrs(name string, args any) templ.Attributes {
	validateHookName(name)
	attrs := templ.Attributes{"data-tc-hook": name}
	if args != nil {
		enc, err := json.Marshal(args)
		if err != nil {
			panic("templatic: hook " + name + " args: " + err.Error())
		}
		attrs["data-tc-hook-args"] = string(enc)
	}
	return attrs
}

func validateHookName(name string) {
	if !markup.ValidName(name) {
		panic("templatic: hook name must match [A-Za-z0-9_.-]+: " + name)
	}
}
