package ui

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/templ"
)

// Region marks its children as the live region published under topic, with
// the page supplying the initial render. It emits the region marker itself, so
// do not pass a SessionRegion.Render or another region component that already
// emits a marker as comp.
func Region(topic string, comp templ.Component, opts ...Option) templ.Component {
	if !markup.ValidName(topic) {
		panic("templatic: region topic must match [A-Za-z0-9_.-]+: " + topic)
	}
	cfg := buildConfig(opts)
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		var body bytes.Buffer
		if comp != nil {
			if err := comp.Render(ctx, &body); err != nil {
				return err
			}
			if strings.Contains(body.String(), "data-tc-region=") {
				log.Printf("templatic: ui.Region(%q) wraps markup with another data-tc-region marker; render the region directly instead of nesting ui.Region", topic)
			}
		}
		if _, err := fmt.Fprintf(w, `<div data-tc-region=%q`, topic); err != nil {
			return err
		}
		if err := cfg.writeExtras(w); err != nil {
			return err
		}
		if _, err := io.WriteString(w, `>`); err != nil {
			return err
		}
		if _, err := w.Write(body.Bytes()); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</div>`)
		return err
	})
}
