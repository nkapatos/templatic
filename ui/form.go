package ui

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/nkapatos/templatic/templ"

	"github.com/nkapatos/templatic/internal/form"
	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/internal/pagestate"
	"github.com/nkapatos/templatic/live"
)

// Form renders a form that POSTs to action, enhanced by the runtime with
// JavaScript and posted natively without it; name labels the command for the
// runtime.
//
// Deprecated: use FormFor.
func Form(name string, action string, opts ...FormOption) templ.Component {
	return renderForm(name, action, buildConfig(opts))
}

func renderForm(name, action string, cfg elemConfig) templ.Component {
	if !markup.ValidName(name) {
		panic("templatic: form command must match [A-Za-z0-9_.-]+: " + name)
	}
	if action == "" && !cfg.actionless {
		panic("templatic: form needs an action URL")
	}
	if cfg.swaps != "" && !markup.ValidName(cfg.swaps) {
		panic("templatic: swap target must match [A-Za-z0-9_.-]+: " + cfg.swaps)
	}
	extra := ""
	if cfg.multipart {
		extra = ` enctype="multipart/form-data" data-tc-multipart`
	}
	actionAttr := ""
	if action != "" {
		actionAttr = fmt.Sprintf(` action=%q`, templ.EscapeString(action))
	}
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if cfg.failed != nil {
			ctx = context.WithValue(ctx, failedKey{}, failedRender{form: cfg.failed, cmd: name})
		}
		if _, err := fmt.Fprintf(w,
			`<form method="POST"%s data-tc-form=%q%s`,
			actionAttr, name, extra); err != nil {
			return err
		}
		if cfg.swaps != "" {
			if _, err := fmt.Fprintf(w, ` data-tc-swaps=%q`, cfg.swaps); err != nil {
				return err
			}
		}
		if cfg.resetOnSuccess {
			if _, err := io.WriteString(w, ` data-tc-reset-on-success`); err != nil {
				return err
			}
		}
		if len(cfg.clearOnSuccess) > 0 {
			enc, err := json.Marshal(cfg.clearOnSuccess)
			if err != nil {
				return err
			}
			if err := markup.WriteStrings(w, ` data-tc-clear-on-success="`, markup.EscapeAttr(string(enc)), `"`); err != nil {
				return err
			}
		}
		if cfg.focusOnSuccess != "" {
			if err := markup.WriteStrings(w, ` data-tc-focus-on-success="`, markup.EscapeAttr(cfg.focusOnSuccess), `"`); err != nil {
				return err
			}
		}
		if err := cfg.writeExtras(w); err != nil {
			return err
		}
		if _, err := io.WriteString(w, `>`); err != nil {
			return err
		}
		if ps := pagestate.From(ctx); ps != nil && ps.Tokens != nil {
			if id := ps.Tokens.SubmitID(); id != "" {
				if _, err := fmt.Fprintf(w, `<input type="hidden" name=%q value=%q>`,
					form.SubmitField, id); err != nil {
					return err
				}
			}
		}
		if children := templ.GetChildren(ctx); children != nil {
			if err := children.Render(ctx, w); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, `</form>`)
		return err
	})
}

// FormOption configures a Form.
type FormOption = Option

// Multipart makes a FormFor form post multipart/form-data, for file fields.
func Multipart() FormOption { return func(c *elemConfig) { c.multipart = true } }

// ClearOnSuccess clears the named fields after a successful form submit.
// Repeated calls accumulate; it panics when no field is named or a name is empty.
func ClearOnSuccess(fields ...string) FormOption {
	if len(fields) == 0 {
		panic("templatic: ClearOnSuccess needs at least one field")
	}
	for _, field := range fields {
		if field == "" {
			panic("templatic: ClearOnSuccess field name is empty")
		}
	}
	return func(c *elemConfig) {
		for _, field := range fields {
			if !slices.Contains(c.clearOnSuccess, field) {
				c.clearOnSuccess = append(c.clearOnSuccess, field)
			}
		}
	}
}

// ResetOnSuccess resets the form to its defaults after a successful submit.
func ResetOnSuccess() FormOption { return func(c *elemConfig) { c.resetOnSuccess = true } }

// FocusOnSuccess focuses the named field after a successful form submit. It
// panics on an empty name.
func FocusOnSuccess(field string) FormOption {
	if field == "" {
		panic("templatic: FocusOnSuccess needs a field name")
	}
	return func(c *elemConfig) { c.focusOnSuccess = field }
}

// FormFor renders a form enhanced by the runtime, using the handler registered
// with cmd.Handle. With [PostTo] the same form also posts natively to that
// action URL through cmd.Form; without it the runtime posts to the command
// endpoint and there is no native fallback. It panics when In has a field no
// form can fill.
func FormFor[In any](cmd *live.Command[In], opts ...Option) templ.Component {
	if err := form.Check(reflect.TypeFor[In]()); err != nil {
		panic("templatic: ui.FormFor(" + cmd.Name() + "): " + err.Error())
	}
	cfg := buildConfig(opts)
	action := cfg.postTo
	if action == "" {
		cfg.actionless = true
	}
	if cfg.swaps == "" {
		cfg.swaps = cmd.SwapTopic()
	}
	return renderForm(cmd.Name(), action, cfg)
}

// failedForm is a refused submission: what was sent and why.
type failedForm struct {
	values  url.Values
	fields  map[string]string
	message string
}

type failedKey struct{}

// failedRender is what a Form puts in the context of its children: the
// refused submission and the form's command, which names the error slots.
type failedRender struct {
	form *failedForm
	cmd  string
}

// slotID is the id of field's error slot in the form of command cmd.
func slotID(cmd, field string) string {
	return "tc-" + cmd + "-" + strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return '_'
		}
		return r
	}, field)
}

// Hidden renders a hidden input carrying name's value; use it in a form whose
// action URL is omitted to supply input the runtime cannot take from a route.
func Hidden(name, value string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		return markup.WriteStrings(w, `<input type="hidden" name="`, markup.EscapeAttr(name),
			`" value="`, markup.EscapeAttr(value), `">`)
	})
}

// Refused returns a Command.Form invalid callback: refused input renders
// render(r, Failed(r, err)) with 422, and other errors answer their status.
func Refused(render func(r *http.Request, failed Option) templ.Component) func(http.ResponseWriter, *http.Request, error) {
	return func(rw http.ResponseWriter, r *http.Request, err error) {
		if len(live.InputErrors(err)) == 0 {
			status := live.HTTPStatus(err)
			http.Error(rw, http.StatusText(status), status)
			return
		}
		templ.Handler(render(r, Failed(r, err)), templ.WithStatus(http.StatusUnprocessableEntity)).ServeHTTP(rw, r)
	}
}

// Failed re-renders a form after a refused native POST with the errors from
// cmd.Decode; a nil err changes nothing.
func Failed(r *http.Request, err error) Option {
	ies := live.InputErrors(err)
	if len(ies) == 0 {
		return nil
	}
	f := &failedForm{fields: map[string]string{}}
	if r != nil {
		f.values = r.PostForm
	}
	var whole []string
	for _, ie := range ies {
		if ie.Field == "" {
			whole = append(whole, ie.Message)
		} else if _, dup := f.fields[ie.Field]; !dup {
			f.fields[ie.Field] = ie.Message
		}
	}
	f.message = strings.Join(whole, "; ")
	return func(c *elemConfig) { c.failed = f }
}

// FieldError renders the error slot of field name; place it inside the form. Class and Attrs style it.
func FieldError(name string, opts ...Option) templ.Component {
	cfg := buildConfig(opts)
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		msg, id := "", ""
		if fr, ok := ctx.Value(failedKey{}).(failedRender); ok {
			if msg = fr.form.fields[name]; msg != "" {
				id = ` id="` + templ.EscapeString(slotID(fr.cmd, name)) + `"`
			}
		}
		if err := markup.WriteStrings(w, `<span`, id, ` data-tc-field-error="`, templ.EscapeString(name), `" aria-live="polite"`); err != nil {
			return err
		}
		if err := cfg.writeExtras(w); err != nil {
			return err
		}
		return markup.WriteStrings(w, `>`, templ.EscapeString(msg), `</span>`)
	})
}

// FieldAttrs returns the attributes field name's input takes after Failed refused it (aria-invalid, aria-describedby naming its FieldError), as the runtime sets them with JavaScript; otherwise none.
func FieldAttrs(ctx context.Context, name string) templ.Attributes {
	if fr, ok := ctx.Value(failedKey{}).(failedRender); ok && fr.form.fields[name] != "" {
		id := slotID(fr.cmd, name)
		// data-tc-described lets the runtime clear the link (internal/clientruntime/ts/forms.ts).
		return templ.Attributes{"aria-invalid": "true", "aria-describedby": id, "data-tc-described": id}
	}
	return templ.Attributes{}
}

// FormError renders the error slot for errors that name no field. Class and Attrs style it.
func FormError(opts ...Option) templ.Component {
	cfg := buildConfig(opts)
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		msg := ""
		if fr, ok := ctx.Value(failedKey{}).(failedRender); ok {
			msg = fr.form.message
		}
		if err := markup.WriteStrings(w, `<span data-tc-form-error aria-live="polite"`); err != nil {
			return err
		}
		if err := cfg.writeExtras(w); err != nil {
			return err
		}
		return markup.WriteStrings(w, `>`, templ.EscapeString(msg), `</span>`)
	})
}

// FieldValue returns the value submitted for name after Failed, else fallback.
func FieldValue(ctx context.Context, name, fallback string) string {
	if fr, ok := ctx.Value(failedKey{}).(failedRender); ok {
		if v, sent := fr.form.values[name]; sent && len(v) > 0 {
			return v[0]
		}
	}
	return fallback
}

// FieldValues returns every value submitted for name after Failed, else
// fallback; a cleared group yields nil, not fallback.
func FieldValues(ctx context.Context, name string, fallback []string) []string {
	if fr, ok := ctx.Value(failedKey{}).(failedRender); ok {
		return fr.form.values[name]
	}
	return fallback
}
