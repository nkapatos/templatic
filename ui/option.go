package ui

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/templ"
)

// Option configures a component's element: Swaps, Class, Attrs, Multipart or
// PostTo where the component supports it.
type Option func(*elemConfig)

type elemConfig struct {
	swaps          string
	postTo         string
	actionless     bool
	multipart      bool
	class          string
	attrs          templ.Attributes
	failed         *failedForm
	resetOnSuccess bool
	clearOnSuccess []string
	focusOnSuccess string
}

func buildConfig(opts []Option) elemConfig {
	var c elemConfig
	for _, o := range opts {
		if o != nil {
			o(&c)
		}
	}
	return c
}

// PostTo gives a Button or FormFor a native fallback action URL: the runtime
// enhances the same form, and without JavaScript it posts the input there. It
// panics on an empty URL.
func PostTo(action string) Option {
	if action == "" {
		panic("templatic: PostTo needs an action URL")
	}
	return func(c *elemConfig) { c.postTo = action }
}

// Class adds CSS classes to the element; repeated calls accumulate.
func Class(classes ...string) Option {
	return func(c *elemConfig) {
		for _, cl := range classes {
			if cl = strings.TrimSpace(cl); cl != "" {
				c.class = strings.TrimSpace(c.class + " " + cl)
			}
		}
	}
}

// Attrs adds attributes to the element: a string is escaped, true renders a
// bare attribute, false omits it. It panics on data-tc-* markers other than
// a Hook's, on attributes the element owns, and on a second Hook from another
// Attrs option (combine hooks with Hooks).
func Attrs(a templ.Attributes) Option {
	for k := range a {
		l := strings.ToLower(k)
		if l == "data-tc-hook" || l == "data-tc-hook-args" {
			continue
		}
		if strings.HasPrefix(l, "data-tc") || l == "href" || l == "type" || l == "class" || l == "action" || l == "method" || l == "enctype" || !validAttrName(l) {
			panic("templatic: Attrs cannot set " + k)
		}
	}
	_, hasHook := a["data-tc-hook"]
	return func(c *elemConfig) {
		if c.attrs == nil {
			c.attrs = templ.Attributes{}
		}
		if _, dup := c.attrs["data-tc-hook"]; dup && hasHook {
			panic("templatic: Attrs received a second hook; combine them with ui.Hooks")
		}
		for k, v := range a {
			c.attrs[k] = v
		}
	}
}

func validAttrName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '-' || r == '_' || r == ':' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func (c elemConfig) writeExtras(w io.Writer) error {
	if c.class != "" {
		if err := markup.WriteStrings(w, ` class="`, templ.EscapeString(c.class), `"`); err != nil {
			return err
		}
	}
	if len(c.attrs) == 0 {
		return nil
	}
	for _, k := range slices.Sorted(maps.Keys(c.attrs)) {
		var err error
		switch v := c.attrs[k].(type) {
		case bool:
			if v {
				err = markup.WriteStrings(w, " ", k)
			}
		case nil:
		default:
			err = markup.WriteStrings(w, " ", k, `="`, templ.EscapeString(fmt.Sprint(v)), `"`)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
