package ui_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/ui"
)

type addIn struct {
	N     int    `json:"n"`
	Title string `json:"title"`
}

func (in addIn) Validate() error {
	var errs []error
	if in.N > 100 {
		errs = append(errs, live.Invalid("n", "at most 100"))
	}
	if in.Title == "" {
		errs = append(errs, live.Invalid("", "nothing to add"))
	}
	return errors.Join(errs...)
}

var add = live.NewCommand[addIn]("count.add")

var fields = templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
	if _, err := io.WriteString(w, `<input name="n" value="`+templ.EscapeString(ui.FieldValue(ctx, "n", "1"))+`">`); err != nil {
		return err
	}
	if err := ui.FieldError("n").Render(ctx, w); err != nil {
		return err
	}
	return ui.FormError().Render(ctx, w)
})

func renderForm(t *testing.T, opts ...ui.Option) string {
	t.Helper()
	var buf bytes.Buffer
	ctx := templ.WithChildren(context.Background(), fields)
	if err := ui.FormFor(add, append([]ui.Option{ui.PostTo("/add")}, opts...)...).Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestFormFirstRenderHasEmptySlotsAndDefaults(t *testing.T) {
	got := renderForm(t)
	for _, want := range []string{
		`value="1"`,
		`<span data-tc-field-error="n" aria-live="polite"></span>`,
		`<span data-tc-form-error aria-live="polite"></span>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
}

func TestFormForRefusesNonFormInput(t *testing.T) {
	type nested struct {
		Addr struct{ City string } `json:"addr"`
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "not a form field") {
			t.Fatalf("panic = %v", r)
		}
	}()
	_ = ui.FormFor(live.NewCommand[nested]("x.nested"), ui.PostTo("/x"))
}

func TestFieldValuesKeepsTheSubmittedSelection(t *testing.T) {
	var got []string
	tags := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		got = ui.FieldValues(ctx, "tags", []string{"default"})
		return nil
	})
	render := func(opts ...ui.Option) []string {
		t.Helper()
		got = nil
		ctx := templ.WithChildren(context.Background(), tags)
		if err := ui.FormFor(add, append([]ui.Option{ui.PostTo("/add")}, opts...)...).Render(ctx, io.Discard); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if v := render(); strings.Join(v, ",") != "default" {
		t.Fatalf("first render: %v", v)
	}
	for body, want := range map[string]string{"n=x&tags=a&tags=c": "a,c", "n=x": ""} {
		r := httptest.NewRequest("POST", "/add", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, err := add.Decode(r)
		if v := render(ui.Failed(r, err)); strings.Join(v, ",") != want {
			t.Fatalf("%s: got %v, want %q", body, v, want)
		}
	}
}

func TestFormForWithoutActionUsesTheCommandEndpoint(t *testing.T) {
	var buf bytes.Buffer
	ctx := templ.WithChildren(context.Background(), fields)
	if err := ui.FormFor(add).Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `<form method="POST" data-tc-form="count.add">`) || strings.Contains(got, ` action=`) {
		t.Fatalf("actionless form: %s", got)
	}
}

func TestHiddenRendersAHiddenInput(t *testing.T) {
	var buf bytes.Buffer
	if err := ui.Hidden("item_id", `a"b`).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `type="hidden"`) || !strings.Contains(got, `name="item_id"`) || !strings.Contains(got, `a&quot;b`) {
		t.Fatalf("hidden input: %s", got)
	}
}

func TestRefusedRendersInputErrorsAndStatusErrors(t *testing.T) {
	cb := ui.Refused(func(_ *http.Request, failed ui.Option) templ.Component {
		return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
			return ui.FormFor(add, failed, ui.PostTo("/add")).Render(templ.WithChildren(ctx, fields), w)
		})
	})
	r := httptest.NewRequest("POST", "/add", strings.NewReader("n=101"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	cb(rec, r, live.Invalid("n", "at most 100"))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "at most 100") {
		t.Fatalf("refused input: %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	cb(rec, r, live.NotFound("gone"))
	if rec.Code != http.StatusNotFound || rec.Body.String() != "Not Found\n" {
		t.Fatalf("status error: %d %q", rec.Code, rec.Body.String())
	}
}

func TestFormSuccessOptionsRender(t *testing.T) {
	got := renderForm(t,
		ui.ResetOnSuccess(),
		ui.ClearOnSuccess("title", "n"),
		ui.ClearOnSuccess("n", `body"text`),
		ui.FocusOnSuccess(`body"text`),
	)
	for _, want := range []string{
		`data-tc-reset-on-success`,
		`data-tc-clear-on-success="[&quot;title&quot;,&quot;n&quot;,&quot;body\&quot;text&quot;]"`,
		`data-tc-focus-on-success="body&quot;text"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	plain := renderForm(t)
	for _, marker := range []string{"data-tc-reset-on-success", "data-tc-clear-on-success", "data-tc-focus-on-success"} {
		if strings.Contains(plain, marker) {
			t.Fatalf("default form has %s: %s", marker, plain)
		}
	}
}

func TestFormSuccessOptionsRejectEmptyNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func()
	}{
		{"clear none", func() { ui.ClearOnSuccess() }},
		{"clear empty", func() { ui.ClearOnSuccess("") }},
		{"focus empty", func() { ui.FocusOnSuccess("") }},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: expected panic", tc.name)
				}
			}()
			tc.call()
		}()
	}
}
