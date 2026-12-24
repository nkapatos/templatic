package live

import (
	"encoding/json/v2"
	"errors"
	"net/http"
)

// CommandHandler runs an action raised from the page; a non-nil result is sent to
// the client, nil answers 204, and At(url) moves the address.
type CommandHandler func(s *Session, args Args) (any, error)

// MissingCommandError reports an action with no registered handler.
type MissingCommandError struct{ Action string }

func (e *MissingCommandError) Error() string {
	return "live: no handler for action " + e.Action
}

const maxCommandBytes = 1 << 20

func tooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

type commandsHandler struct{ world *World }

func (h *commandsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(FormHeader) != "" {
		h.serveForm(w, r)
		return
	}
	var req commandRequest
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxCommandBytes), &req); err != nil {
		if tooLarge(err) {
			http.Error(w, "live: command payload over 1 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "live: bad command payload", http.StatusBadRequest)
		return
	}
	if req.SID != "" && req.Action == "" && req.Page != "" {
		h.reportPage(w, req)
		return
	}
	if req.SID != "" && req.Action == "" && (len(req.Subscribe) > 0 || len(req.Unsubscribe) > 0) {
		h.subscribe(w, req)
		return
	}
	if req.SID == "" || req.Action == "" {
		http.Error(w, "live: sid and action required", http.StatusBadRequest)
		return
	}
	args := jsonArgs(req.Args)

	h.world.mu.RLock()
	s, sessionOK := h.world.sessions[req.SID]
	fn, commandOK := h.world.commands[req.Action]
	h.world.mu.RUnlock()

	if !sessionOK {
		http.Error(w, "live: unknown session; (re)connect the stream first",
			http.StatusConflict)
		return
	}
	if !commandOK {
		http.Error(w, (&MissingCommandError{Action: req.Action}).Error(),
			http.StatusNotFound)
		return
	}

	if c, ok := h.world.readSubmit(req.Submit, s); ok && c.SID == s.sid {
		w.Header().Set(SubmitHeader, h.world.mintSubmit(s.sid))
		sub, first := h.world.claimSubmit(c)
		if !first {
			sub.replayJS(w)
			return
		}
		tee := &responseTee{ResponseWriter: w}
		settled := false
		defer func() {
			if !settled {
				sub.settle(false)
			}
		}()
		h.run(tee, r, s, fn, args)
		sub.js, sub.status, sub.ctype, sub.body = true, tee.status, tee.Header().Get("Content-Type"), tee.body.Bytes()
		sub.truncated = tee.truncated
		settled = true
		sub.settle(tee.status >= 200 && tee.status < 300)
		return
	}
	h.run(w, r, s, fn, args)
}

// serveForm answers a runtime form POST sent to the command endpoint when the
// form has no action URL of its own.
func (h *commandsHandler) serveForm(w http.ResponseWriter, r *http.Request) {
	action := r.Header.Get(FormActionHeader)
	if action == "" {
		http.Error(w, "live: form action required", http.StatusBadRequest)
		return
	}
	s := h.world.SessionFor(r)
	if s == nil || s.isRetired() {
		http.Error(w, "live: unknown session; (re)connect the stream first", http.StatusConflict)
		return
	}
	args, err := formBodyArgs(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	h.world.mu.RLock()
	fn, ok := h.world.commands[action]
	h.world.mu.RUnlock()
	if !ok {
		http.Error(w, (&MissingCommandError{Action: action}).Error(), http.StatusNotFound)
		return
	}
	h.world.serveRuntimeForm(w, r, s, fn, args)
}

func (h *commandsHandler) run(w http.ResponseWriter, r *http.Request, s *Session, fn commandFunc, args Args) {
	info := h.world.captureRequest(r, s.params)
	s.mu.Lock()
	s.cmdReq = info
	s.mu.Unlock()

	result, err := fn(s, r, args)
	if err != nil {
		var mce *MissingCommandError
		if errors.As(err, &mce) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeFailure(w, err)
		return
	}
	writeCommandResult(w, s, result)
}

// writeCommandResult answers a successful handler result.
func writeCommandResult(w http.ResponseWriter, s *Session, result any) {
	if result == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if push, ok := result.(Push); ok {
		writePush(w, s, push)
		return
	}
	var envelope any = struct {
		Result any `json:"result"`
	}{Result: result}
	if next, ok := result.(redirect); ok {
		envelope = struct {
			Redirect string `json:"redirect"`
		}{Redirect: next.url}
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		http.Error(w, "live: command result is not encodable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(append(payload, '\n'))
}

// writeFailure answers a handler's error: the input envelope, a StatusError's code, else a bare 500.
func writeFailure(w http.ResponseWriter, err error) {
	if WriteInputError(w, err) || writeStatusError(w, err) {
		return
	}
	// Unclassified errors are not exposed to the client.
	http.Error(w, "live: command failed", http.StatusInternalServerError)
}

// writePush answers a Push; the client pushes (or replaces the entry with) the URL on success, so it is the page's address from now on.
func writePush(w http.ResponseWriter, s *Session, push Push) {
	s.setReportedURL(push.URL())
	payload, err := json.Marshal(struct {
		URL     string `json:"url"`
		Replace bool   `json:"replace,omitzero"`
	}{URL: push.URL(), Replace: push.Replaces()})
	if err != nil {
		http.Error(w, "live: command result is not encodable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(append(payload, '\n'))
}

func (h *commandsHandler) reportPage(w http.ResponseWriter, req commandRequest) {
	h.world.mu.RLock()
	s := h.world.sessions[req.SID]
	h.world.mu.RUnlock()
	if s == nil || s.isRetired() {
		http.Error(w, "live: unknown session", http.StatusConflict)
		return
	}
	floor, ok := s.setReportedURL(req.Page)
	if !ok {
		http.Error(w, "live: bad page address", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, struct {
		SwapFloor uint64 `json:"swapFloor"`
	}{SwapFloor: floor})
}

// subscribe answers 204 at once; what the page lacks arrives on its stream, after the frames already queued.
func (h *commandsHandler) subscribe(w http.ResponseWriter, req commandRequest) {
	h.world.mu.RLock()
	s, ok := h.world.sessions[req.SID]
	h.world.mu.RUnlock()
	if !ok || s.isRetired() {
		http.Error(w, "live: unknown session; (re)connect the stream first", http.StatusConflict)
		return
	}
	s.unsubscribeTopics(req.Unsubscribe)
	if err := s.subscribe(req.Subscribe); err != nil {
		http.Error(w, "live: subscribe failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
