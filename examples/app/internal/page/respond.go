package page

import (
	"net/http"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"
	"github.com/nkapatos/templatic/ui"
)

// Refused returns a form's refusal handler: refused input goes to render
// with the form's errors and 422; any other error answers its status alone.
func Refused(render func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int)) func(http.ResponseWriter, *http.Request, error) {
	return func(rw http.ResponseWriter, r *http.Request, err error) {
		if len(live.InputErrors(err)) == 0 {
			status := live.HTTPStatus(err)
			http.Error(rw, http.StatusText(status), status)
			return
		}
		render(rw, r, ui.Failed(r, err), http.StatusUnprocessableEntity)
	}
}

// ServeNotFound renders the not-found page with msg and 404.
func ServeNotFound(rw http.ResponseWriter, r *http.Request, msg string) {
	templc.Handler(NotFound(msg), templc.WithStatus(http.StatusNotFound)).ServeHTTP(rw, r)
}
