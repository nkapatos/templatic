package runtime

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templ"
)

// ClientCell renders the topic and initial value of a declared script binding.
func ClientCell[T any](name string, cell *live.Cell[T]) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		if cell == nil {
			return fmt.Errorf("client:cell:%s requires a non-nil cell", name)
		}
		v, version := cell.ValueVersion()
		if err := markup.WriteStrings(w, `<script type="application/tc-cell" data-tc-name="`, markup.EscapeAttr(name), `" data-tc-topic="`, markup.EscapeAttr(cell.Name()), `">`); err != nil {
			return err
		}
		if err := json.MarshalWrite(w, struct {
			Value   T      `json:"v"`
			Version uint64 `json:"ver"`
		}{v, version}, jsontext.EscapeForHTML(true)); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</script>`)
		return err
	})
}
