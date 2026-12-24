package templatic

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/nkapatos/templatic/templ"
)

// ComponentProps renders the explicit JSON snapshot for a scripted component.
func ComponentProps(id string, props any) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		if _, err := fmt.Fprintf(w, `<script type="application/tc-props" data-tc-for=%q>`, id); err != nil {
			return err
		}
		if props != nil {
			if err := json.MarshalWrite(w, props, jsontext.EscapeForHTML(true)); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, `</script>`)
		return err
	})
}
