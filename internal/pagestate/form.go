package pagestate

import (
	"context"
	"io"

	"github.com/nkapatos/templatic/internal/form"
	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/templ"
)

// WriteFormSubmitToken writes the native submission ID when page tokens are available.
func WriteFormSubmitToken(ctx context.Context, w io.Writer) error {
	if s := From(ctx); s != nil && s.Tokens != nil {
		if id := s.Tokens.SubmitID(); id != "" {
			return markup.WriteStrings(w, `<input type="hidden" name="`, form.SubmitField, `" value="`, templ.EscapeString(id), `">`)
		}
	}
	return nil
}
