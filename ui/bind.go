package ui

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/nkapatos/templatic/internal/markup"
)

// Text binds an element's text content to the named signal in the component's script.
func Text(name string) templ.Attributes {
	validateBindingName(name)
	return templ.Attributes{"data-tc-text": name}
}

// Model binds a form control's value to the named signal in the component's script.
func Model(name string) templ.Attributes {
	validateBindingName(name)
	return templ.Attributes{"data-tc-model": name}
}

// Show binds an element's visibility to the named boolean signal in the component's script.
func Show(name string) templ.Attributes {
	validateBindingName(name)
	return templ.Attributes{"data-tc-show": name}
}

// On binds a DOM event to the named handler function in the component's script.
func On(event, handler string) templ.Attributes {
	if !markup.ValidName(event) || strings.HasPrefix(event, "data-") {
		panic("templatic: event name must match [A-Za-z0-9_.-]+: " + event)
	}
	validateBindingName(handler)
	return templ.Attributes{"data-tc-on-" + strings.ToLower(event): handler}
}

func validateBindingName(name string) {
	if name == "" {
		panic("templatic: binding name must not be empty")
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9'
		if !ok {
			panic("templatic: binding name must be a JS identifier: " + name)
		}
	}
}
