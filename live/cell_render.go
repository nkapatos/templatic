package live

import (
	"context"
	"io"
	"strings"

	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/templ"
)

// Render writes the current value as escaped text that stays live on the page.
func (c *Cell[T]) Render(_ context.Context, w io.Writer) error {
	return renderCell(w, c.name, c.Get())
}

// Render returns a session cell component with the page's initial value.
func (d *SessionCellDecl[T]) Render(value T) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		return renderCell(w, d.topic, value)
	})
}

func renderCell(w io.Writer, topic string, value any) error {
	return markup.WriteStrings(w, `<span data-tc-cell="`, topic, `">`, templ.EscapeString(markup.RenderCellValue(value)), `</span>`)
}

// Attr binds a class, value, data-* or aria-* attribute to the cell, panicking for unsafe names.
func (c *Cell[T]) Attr(name string) templ.Attributes {
	return cellAttrs(c.name, name, c.Get())
}

// Attr binds an allowed attribute to a session cell with the page's initial value.
func (d *SessionCellDecl[T]) Attr(name string, value T) templ.Attributes {
	return cellAttrs(d.topic, name, value)
}

func cellAttrs(topic, name string, value any) templ.Attributes {
	a := strings.ToLower(name)
	ok := a == "class" || a == "value" ||
		(strings.HasPrefix(a, "data-") && len(a) > len("data-") && !strings.HasPrefix(a, "data-tc-")) ||
		(strings.HasPrefix(a, "aria-") && len(a) > len("aria-"))
	if !ok || !markup.ValidName(a) {
		panic("templatic: a cell can bind only data-*, aria-*, class or value, not " + name)
	}
	out := templ.Attributes{"data-tc-a": "", "data-tc-a-" + a: topic}
	if s := markup.RenderCellValue(value); s != "" {
		out[a] = s
	}
	return out
}
