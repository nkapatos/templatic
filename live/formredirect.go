package live

import (
	"bytes"
	"net/http"
)

// FormRequestHeader marks a form post made by the runtime rather than by the
// browser without JavaScript.
const FormRequestHeader = "X-TC-Form"

// RedirectHeader carries the target of a form handler's redirect on a response
// the runtime follows in place.
const RedirectHeader = "X-TC-Redirect"

// FormRedirect answers a form handler's redirect as RedirectHeader when the
// request came from the runtime, which cannot read a redirect's location, and
// leaves a plain form post to the browser. Wrap the handler a form posts to; a
// response is held until it is complete, so the handler must not stream.
func FormRedirect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(FormRequestHeader) == "" {
			next.ServeHTTP(w, r)
			return
		}
		t := &redirectTee{ResponseWriter: w}
		next.ServeHTTP(t, r)
		t.finish()
	})
}

// redirectTee holds a handler's response so a redirect can be answered as a
// header instead.
type redirectTee struct {
	http.ResponseWriter
	status int
	wrote  bool
	body   bytes.Buffer
}

func (t *redirectTee) WriteHeader(code int) {
	if t.wrote {
		return
	}
	t.wrote = true
	t.status = code
}

func (t *redirectTee) Write(b []byte) (int, error) {
	if !t.wrote {
		t.WriteHeader(http.StatusOK)
	}
	return t.body.Write(b)
}

func (t *redirectTee) finish() {
	h := t.Header()
	if t.wrote && t.status >= 300 && t.status < 400 {
		if to := h.Get("Location"); to != "" {
			h.Del("Location")
			h.Del("Content-Type")
			h.Del("Content-Length")
			h.Set(RedirectHeader, to)
			t.ResponseWriter.WriteHeader(http.StatusOK)
			return
		}
	}
	if !t.wrote {
		t.ResponseWriter.WriteHeader(http.StatusOK)
		return
	}
	t.ResponseWriter.WriteHeader(t.status)
	if t.body.Len() > 0 {
		_, _ = t.ResponseWriter.Write(t.body.Bytes())
	}
}
