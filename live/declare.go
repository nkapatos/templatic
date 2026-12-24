package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/nkapatos/templatic/templ"

	"github.com/nkapatos/templatic/internal/form"
)

// Command is a typed command declaration: an action name bound to input type In.
type Command[In any] struct {
	name  string
	swaps string
}

// NewCommand declares a command; it panics on a name outside [A-Za-z0-9_.-]+.
func NewCommand[In any](name string) *Command[In] {
	validateTopic(name)
	return &Command[In]{name: name}
}

// Swaps declares the session region this command swaps and returns c. A region
// whose renderer raises this command forms an initialization cycle if a package
// var declares the region and names c.Swaps(region.Topic()); declare the region
// with a topic const or bind Renders in init.
func (c *Command[In]) Swaps(topic string) *Command[In] {
	validateTopic(topic)
	c.swaps = topic
	return c
}

// Name returns the action name.
func (c *Command[In]) Name() string { return c.name }

// SwapTopic returns the region declared with Swaps, or "".
func (c *Command[In]) SwapTopic() string { return c.swaps }

// Handle registers fn as the command's handler on w; runtime commands and form
// posts served through Form share it.
func (c *Command[In]) Handle(w *World, fn func(s *Session, in In) (any, error)) {
	w.Command(c.name, Handle(fn))
}

// HandleRequest registers fn like Handle and also passes the HTTP request that
// carried the command or form post. The request's form and path values are
// already parsed; its body is consumed.
func (c *Command[In]) HandleRequest(w *World, fn func(r *http.Request, s *Session, in In) (any, error)) {
	w.command(c.name, func(s *Session, r *http.Request, args Args) (any, error) {
		in, err := decodeInput[In](args)
		if err != nil {
			return nil, err
		}
		return fn(r, s, in)
	})
}

// Decode reads the command's input from a form POST and runs Validate.
func (c *Command[In]) Decode(r *http.Request) (In, error) { return DecodeForm[In](r) }

// DecodeForm decodes a form POST into In and runs In.Validate; route wildcards win
// over form fields.
func DecodeForm[In any](r *http.Request) (In, error) {
	args, err := formRequestArgs[In](r)
	if err != nil {
		var zero In
		return zero, err
	}
	return decodeInput[In](args)
}

// postedFormArgs parses the request form and copies its fields.
func postedFormArgs(r *http.Request) (url.Values, error) {
	// ParseForm first: for a urlencoded body ParseMultipartForm hides ParseForm's error.
	err := r.ParseForm()
	if err == nil {
		if err = r.ParseMultipartForm(32 << 20); errors.Is(err, http.ErrNotMultipart) {
			err = nil
		}
	}
	if err != nil {
		if tooLarge(err) {
			return nil, Status(http.StatusRequestEntityTooLarge, "request body too large")
		}
		return nil, &InputError{Message: "malformed form"}
	}
	vals := make(url.Values, len(r.PostForm))
	for name, v := range r.PostForm {
		vals[name] = v
	}
	return vals, nil
}

// formRequestArgs reads the posted fields and route wildcards into Args.
func formRequestArgs[In any](r *http.Request) (Args, error) {
	vals, err := postedFormArgs(r)
	if err != nil {
		return Args{}, err
	}
	// Asking per field keeps this independent of the router.
	for _, name := range form.Names(reflect.TypeFor[In]()) {
		if v := r.PathValue(name); v != "" {
			vals[name] = []string{v}
		}
	}
	return formArgs(vals), nil
}

// formBodyArgs reads the posted fields into Args without route wildcards.
func formBodyArgs(r *http.Request) (Args, error) {
	vals, err := postedFormArgs(r)
	if err != nil {
		return Args{}, err
	}
	return formArgs(vals), nil
}

// FormHeader marks a form POST the runtime sent with JavaScript.
const FormHeader = "X-TC-Form"

// FormActionHeader names the command on a runtime form POST to the command endpoint.
const FormActionHeader = "X-TC-Action"

// Form serves the command at the form's own action URL with the handler
// registered through Handle. With JavaScript (FormHeader and SidHeader) it
// runs in the page's session and answers the command result or the 400 input
// envelope, 409 when the session is gone. Without JavaScript the session is
// the one the form's submission id names (s may be nil), success answers 303
// to the result URL (the Referer when there is none) and every error goes to
// invalid, or to plain text when invalid is nil. A repeat of a successful
// submission id answers the first run's outcome without calling the handler
// again; a failed run releases its id so a retry runs the handler.
func (c *Command[In]) Form(w *World, invalid func(w http.ResponseWriter, r *http.Request, err error)) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		js := r.Header.Get(FormHeader) != ""
		var s *Session
		if js {
			if s = w.SessionFor(r); s == nil || s.isRetired() {
				http.Error(rw, "live: unknown session", http.StatusConflict)
				return
			}
		}
		args, err := formRequestArgs[In](r)
		if err != nil {
			if js {
				writeFailure(rw, err)
			} else {
				formFailure(rw, r, err, invalid)
			}
			return
		}
		w.mu.RLock()
		fn, ok := w.commands[c.name]
		w.mu.RUnlock()
		if !ok {
			http.Error(rw, (&MissingCommandError{Action: c.name}).Error(), http.StatusNotFound)
			return
		}
		if js {
			w.serveRuntimeForm(rw, r, s, fn, args)
			return
		}
		claims, guarded := w.readSubmit(r.PostForm.Get(form.SubmitField), nil)
		if guarded {
			if s = w.sessionByID(claims.SID, r); s != nil && s.isRetired() {
				s = nil
			}
		}
		// run answers on out and returns the 303 target a native repeat replays.
		run := func(out http.ResponseWriter) (to string, err error) {
			res, ferr := fn(s, r, args)
			return answerForm(out, r, res, ferr, invalid), ferr
		}
		if !guarded {
			_, _ = run(rw)
			return
		}
		sub, first := w.claimSubmit(claims)
		if !first {
			sub.replayForm(rw, r)
			return
		}
		settled := false
		defer func() {
			if !settled {
				sub.settle(false)
			}
		}()
		to, err := run(rw)
		sub.redirect = to
		settled = true
		sub.settle(err == nil)
	})
}

// serveRuntimeForm answers a runtime form POST in session s, using the same
// result and run-once path as runtime commands.
func (w *World) serveRuntimeForm(rw http.ResponseWriter, r *http.Request, s *Session, fn commandFunc, args Args) {
	rw.Header().Set(SubmitHeader, w.mintSubmit(s.sid))
	claims, guarded := w.readSubmit(r.PostForm.Get(form.SubmitField), s)
	if guarded && claims.SID != s.sid {
		guarded = false
	}
	run := func(out http.ResponseWriter) string {
		res, err := fn(s, r, args)
		if err != nil {
			writeFailure(out, err)
			return ""
		}
		writeCommandResult(out, s, res)
		if next, ok := res.(Next); ok {
			return next.nextURL()
		}
		return ""
	}
	if !guarded {
		run(rw)
		return
	}
	sub, first := w.claimSubmit(claims)
	if !first {
		sub.replayJS(rw)
		return
	}
	settled := false
	defer func() {
		if !settled {
			sub.settle(false)
		}
	}()
	tee := &responseTee{ResponseWriter: rw}
	sub.redirect = run(tee)
	sub.js, sub.status, sub.ctype, sub.body = true, tee.status, tee.Header().Get("Content-Type"), tee.body.Bytes()
	sub.truncated = tee.truncated
	settled = true
	sub.settle(tee.status >= 200 && tee.status < 300)
}

// answerForm answers a native POST and returns the 303 target, "" when it did not redirect.
func answerForm(w http.ResponseWriter, r *http.Request, result any, err error, invalid func(http.ResponseWriter, *http.Request, error)) string {
	if err != nil {
		formFailure(w, r, err, invalid)
		return ""
	}
	var to string
	switch v := result.(type) {
	case Push:
		to = v.URL()
	case Next:
		to = v.nextURL()
	default:
		to = sameHostReferer(r)
	}
	if to == "" {
		w.WriteHeader(http.StatusNoContent)
		return ""
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
	return to
}

func formFailure(w http.ResponseWriter, r *http.Request, err error, invalid func(http.ResponseWriter, *http.Request, error)) {
	switch {
	case invalid != nil:
		invalid(w, r, err)
	case len(InputErrors(err)) > 0:
		http.Error(w, inputText(err), http.StatusBadRequest)
	case writeStatusError(w, err):
	default:
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func inputText(err error) string {
	var lines []string
	for _, ie := range InputErrors(err) {
		if ie.Field == "" {
			lines = append(lines, ie.Message)
		} else {
			lines = append(lines, ie.Field+": "+ie.Message)
		}
	}
	return strings.Join(lines, "\n")
}

// SessionCellDecl declares a session-scoped cell with its topic, type and initial
// value.
type SessionCellDecl[T any] struct {
	topic   string
	initial T
}

// DeclareSessionCell declares a session cell that starts at initial unless a
// page-token seed set one. The page owns the first paint on every server
// render, so a session cell is per-attach state and resets on reload.
func DeclareSessionCell[T any](topic string, initial T) *SessionCellDecl[T] {
	validateTopic(topic)
	return &SessionCellDecl[T]{topic: topic, initial: initial}
}

// Topic returns the cell's topic.
func (d *SessionCellDecl[T]) Topic() string { return d.topic }

// Initial returns the declared initial value.
func (d *SessionCellDecl[T]) Initial() T { return d.initial }

// For returns s's cell, creating it on first use.
func (d *SessionCellDecl[T]) For(s *Session) *Cell[T] {
	if s == nil {
		panic(fmt.Errorf("live: session cell %q needs a session", d.topic))
	}
	return SessionCell(s.world, s, d.topic, d.initial)
}

// Get returns s's value of the cell.
func (d *SessionCellDecl[T]) Get(s *Session) T { return d.For(s).Get() }

// Set stores v in s's cell and publishes it to s.
func (d *SessionCellDecl[T]) Set(s *Session, v T) { d.For(s).Set(v) }

// Update applies fn to s's cell atomically and publishes the result.
func (d *SessionCellDecl[T]) Update(s *Session, fn func(old T) T) { d.For(s).Update(fn) }

// Seed presets the cell for the session a page token mints.
func (d *SessionCellDecl[T]) Seed(v T) TokenOption { return SeedCell(d.topic, v) }

// SessionValueDecl declares a server-only session value.
type SessionValueDecl[T any] struct {
	key     string
	initial func() T
}

// DeclareSessionValue declares a session value; initial is called once per session.
func DeclareSessionValue[T any](key string, initial func() T) *SessionValueDecl[T] {
	validateTopic(key)
	if initial == nil {
		initial = func() T { var zero T; return zero }
	}
	return &SessionValueDecl[T]{key: key, initial: initial}
}

// For returns s's value, creating it on first use.
func (d *SessionValueDecl[T]) For(s *Session) *Value[T] {
	if s == nil {
		panic(fmt.Errorf("live: session value %q needs a session", d.key))
	}
	return sessionValue(s.world, s, d.key, d.initial)
}

// Get returns s's value.
func (d *SessionValueDecl[T]) Get(s *Session) T { return d.For(s).Get() }

// Set stores x as s's value.
func (d *SessionValueDecl[T]) Set(s *Session, x T) { d.For(s).Set(x) }

// Update applies fn to s's value atomically.
func (d *SessionValueDecl[T]) Update(s *Session, fn func(old T) T) { d.For(s).Update(fn) }

// SessionRegion is a per-session region: one topic and one renderer over view model
// M.
type SessionRegion[M any] struct {
	topic  string
	render func(M) templ.Component
}

// DeclareSessionRegion declares a session region under topic. Call Renders in
// init or share a topic constant; bind Renders in init when the renderer
// raises a command that swaps this region, to avoid an initialization cycle.
func DeclareSessionRegion[M any](topic string) *SessionRegion[M] {
	validateTopic(topic)
	return &SessionRegion[M]{topic: topic}
}

// Renders binds the region's renderer and returns r. Binding it in init rather
// than a package var initializer breaks a cycle when the renderer refers to a
// command that swaps this region.
func (r *SessionRegion[M]) Renders(fn func(M) templ.Component) *SessionRegion[M] {
	r.render = fn
	return r
}

// Topic returns the region's topic.
func (r *SessionRegion[M]) Topic() string { return r.topic }

// Render returns the region's marker with m's markup as the first paint.
func (r *SessionRegion[M]) Render(m M) templ.Component {
	render := r.mustRender()
	topic := r.topic
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return regionMarker(ctx, w, topic, render(m))
	})
}

// Swap renders m and pushes it to s as the region's latest markup.
func (r *SessionRegion[M]) Swap(s *Session, m M) error {
	if s == nil {
		return fmt.Errorf("live: swap on %q has no session", r.topic)
	}
	return s.world.Swap(s, r.topic, r.mustRender()(m))
}

// Refresh re-renders the region for each session whose page uses it, from model; model returns false
// to skip a session.
func (r *SessionRegion[M]) Refresh(w *World, model func(s *Session) (M, bool)) error {
	render := r.mustRender()
	var first error
	for _, s := range w.liveSessions() {
		if !s.uses(r.topic) {
			continue
		}
		// Order before reading state: a later Refresh or Swap then always carries a newer gen than this one.
		gen := w.swapGen.Add(1)
		m, ok := model(s)
		if !ok {
			continue
		}
		if err := w.swap(s, r.topic, render(m), gen); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (r *SessionRegion[M]) mustRender() func(M) templ.Component {
	if r.render == nil {
		panic(fmt.Errorf("live: region %q has no renderer: call Renders before Render or Swap", r.topic))
	}
	return r.render
}
