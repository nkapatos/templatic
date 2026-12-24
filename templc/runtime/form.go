package runtime

import (
	"github.com/nkapatos/templatic/internal/pagestate"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templ"
)

// FormActionAttrs renders a generated form's native action and enhancement metadata.
func FormActionAttrs(action live.FormAction) templ.Attributes { return action.Attributes() }

// FormSubmitToken renders the submission ID for a generated form when available.
func FormSubmitToken() templ.Component {
	return templ.ComponentFunc(pagestate.WriteFormSubmitToken)
}
