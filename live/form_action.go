package live

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/nkapatos/templatic/internal/form"
	"github.com/nkapatos/templatic/templ"
)

// FormAction binds a native POST form's action URL to a typed command.
type FormAction struct {
	path  string
	name  string
	swaps string
}

// Action binds the form's action to path, which the app serves with Form.
func (c *Command[In]) Action(path string) FormAction {
	u, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, `\`) || u.Host != "" {
		panic("live: form action needs a same-app path: " + path)
	}
	if err := form.Check(reflect.TypeFor[In]()); err != nil {
		panic("live: form action " + c.name + ": " + err.Error())
	}
	return FormAction{path: path, name: c.name, swaps: c.swaps}
}

// Attributes returns the native action and the compiler's enhancement metadata.
func (a FormAction) Attributes() templ.Attributes {
	attrs := templ.Attributes{"action": a.path, "data-tc-form": a.name}
	if a.swaps != "" {
		attrs["data-tc-swaps"] = a.swaps
	}
	return attrs
}

// FormState carries the submitted values and validation errors for a native re-render.
// Its zero value represents a form that has not been submitted.
type FormState struct {
	values  url.Values
	fields  map[string]string
	message string
}

// RejectedForm returns the state of a form refused by input validation.
func RejectedForm(r *http.Request, err error) FormState {
	input := InputErrors(err)
	if len(input) == 0 {
		return FormState{}
	}
	s := FormState{fields: make(map[string]string, len(input))}
	if r != nil {
		s.values = r.PostForm
	}
	var whole []string
	for _, e := range input {
		if e.Field == "" {
			whole = append(whole, e.Message)
		} else if _, exists := s.fields[e.Field]; !exists {
			s.fields[e.Field] = e.Message
		}
	}
	s.message = strings.Join(whole, "; ")
	return s
}

// Rejected reports whether validation refused the submission.
func (s FormState) Rejected() bool { return s.fields != nil }

// Value returns a submitted field's first value, or fallback when absent.
func (s FormState) Value(name, fallback string) string {
	if v := s.values[name]; len(v) > 0 {
		return v[0]
	}
	return fallback
}

// Values returns all the values for a field, defaulting only before submission.
func (s FormState) Values(name string, fallback []string) []string {
	if s.Rejected() {
		return s.values[name]
	}
	return fallback
}

// FieldError returns a field's first validation message, or an empty string.
func (s FormState) FieldError(name string) string { return s.fields[name] }

// Message returns the validation messages not associated with a field.
func (s FormState) Message() string { return s.message }
