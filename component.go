package templatic

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/nkapatos/templatic/templ"

	"github.com/nkapatos/templatic/internal/markup"
)

// ComponentProps renders the JSON props marker for a scripted component; live
// maps prop field names to the cell topics they follow.
func ComponentProps(id string, props any, live ...map[string]string) templ.Component {
	var liveJSON string
	for _, m := range live {
		if len(m) == 0 {
			continue
		}
		b, err := json.Marshal(m)
		if err != nil {
			continue
		}
		liveJSON = string(b)
		break
	}
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := fmt.Fprintf(w, `<script type="application/tc-props" data-tc-for=%q`, id); err != nil {
			return err
		}
		if liveJSON != "" {
			if err := markup.WriteStrings(w, ` data-tc-live="`, markup.EscapeAttr(liveJSON), `"`); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, `>`); err != nil {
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
