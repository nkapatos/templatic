package live

import (
	"context"
	"encoding/json/jsontext"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nkapatos/templatic/internal/markup"
)

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

type streamHandler struct{ world *World }

// A session is reattached only by its newest or previous token, so a guessed sid cannot take it over.
func authorizeReattach(s *Session, token string) bool {
	return s.knowsToken(token)
}

func (h *streamHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sid, token := q.Get("sid"), q.Get("t")
	var params map[string]string
	var seeds map[string]jsontext.Value

	if !canFlush(w) {
		http.Error(w, "live: streaming unsupported", http.StatusInternalServerError)
		return
	}
	rc := http.NewResponseController(w)

	// ?r=1 marks the runtime's manual reconnect, which lets ?u= follow live.At.
	reconnect := r.Header.Get("Last-Event-ID") != "" || q.Get("r") != ""

	// A reconnect cannot see HTTP statuses (EventSource would retry forever), so token failures resync instead.
	reject := func(code int, msg, reason string) {
		if reconnect {
			h.resyncOnly(w, rc, reason)
			return
		}
		http.Error(w, msg, code)
	}

	if token == "" {
		reject(http.StatusBadRequest, "live: page token required", ReasonLost)
		return
	}
	claims, err := h.world.verifyToken(token)
	if err != nil {
		reject(http.StatusForbidden, err.Error(), ReasonLost)
		return
	}
	if sid != "" && sid != claims.SID {
		reject(http.StatusBadRequest, "live: sid does not match page token", ReasonLost)
		return
	}
	sid, params, seeds = claims.SID, claims.Params, claims.Seeds

	if admit := h.world.admit; admit != nil && !admit(r, maps.Clone(params)) {
		h.world.mu.RLock()
		existing := h.world.sessions[sid]
		h.world.mu.RUnlock()
		if existing != nil && authorizeReattach(existing, token) {
			existing.end(ReasonRefused)
		}
		// A refusal is not transient and EventSource cannot see a 403, so the
		// runtime is told by the frame it already understands instead of a status.
		h.resyncOnly(w, rc, ReasonRefused)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := newConn(cancel)
	defer c.finish()
	var (
		s       *Session
		prelude []event
		stale   bool
		resumed bool
	)
	for attempt := 0; ; attempt++ {
		h.world.mu.Lock()
		var known bool
		s, known = h.world.sessions[sid]
		if t, ok := h.world.ended[sid]; ok && t.until.After(h.world.clock()) {
			h.world.mu.Unlock()
			reject(http.StatusForbidden, "live: session ended", t.reason)
			return
		}
		if known {
			s.mu.Lock()
			retired, why := s.retired, s.endReason
			s.mu.Unlock()
			if retired {
				h.world.mu.Unlock()
				reject(http.StatusForbidden, "live: session ended", why)
				return
			}
		}
		if known && !authorizeReattach(s, token) {
			h.world.mu.Unlock()
			reject(http.StatusForbidden, "live: session identity not proven", ReasonLost)
			return
		}
		if !known {
			if reconnect {
				// The server no longer holds the session, so the page's DOM cannot be trusted: resync rather than start a blank one.
				h.world.mu.Unlock()
				h.resyncOnly(w, rc, ReasonLost)
				return
			}
			if claims.Gen > 0 {
				// A reissued token only reattaches.
				h.world.mu.Unlock()
				reject(http.StatusForbidden, "live: session not found", ReasonLost)
				return
			}
			s = &Session{
				world: h.world, sid: sid, token: token, params: params,
				created: h.world.clock(), issued: time.Unix(claims.Issued, 0),
			}
			for topic, raw := range seeds {
				if s.cells == nil {
					s.cells = map[string]cellView{}
				}
				s.cells[topic] = &seedCell{raw: raw}
			}
			h.world.sessions[sid] = s
		}
		h.world.mu.Unlock()

		// The *http.Request itself is never kept.
		info := h.world.captureRequest(r, s.params)
		s.mu.Lock()
		s.req = info
		s.mu.Unlock()
		s.setReportedURL(q.Get("u"))

		var retired bool
		prelude, stale, resumed, retired = s.attach(c)
		if retired {
			if reconnect || attempt > 0 {
				h.resyncOnly(w, rc, ReasonLost)
				return
			}
			continue
		}
		break
	}
	defer s.detach(c) // runs on every exit, including a panicking callback
	if stale {
		s.retire()
		h.resyncOnly(w, rc, ReasonLost)
		return
	}
	if maxAge := h.world.maxAge; maxAge > 0 {
		left := s.created.Add(maxAge).Sub(h.world.clock())
		if left <= 0 {
			s.end(ReasonMaxAge)
			h.resyncOnly(w, rc, ReasonMaxAge)
			return
		}
		t := time.AfterFunc(left, func() { s.end(ReasonMaxAge) })
		defer t.Stop()
	}

	// The page's cells and regions are recorded before the callbacks, so a Swap made in one is not dropped.
	held := parseHeld(q.Get("c"))
	s.replaceUsed(held)
	s.retainCollections(held)

	h.world.mu.RLock()
	onConnect := slices.Clone(h.world.onConnect)
	onResume := slices.Clone(h.world.onResume)
	h.world.mu.RUnlock()
	s.mu.Lock()
	first := !s.connected
	s.connected = true
	s.mu.Unlock()
	if first {
		for _, fn := range onConnect {
			fn(s)
		}
	} else if resumed {
		for _, fn := range onResume {
			fn(s)
		}
	}
	// Fresh or not, the page says which collections it shows and at what version, so a gap since its render is
	// caught up too. A collection that cannot be rendered is skipped: a broken frame would not be repaired.
	// The initial frames carry the cells the page uses, so only collections are subscribed here.
	_ = s.subscribeCollections(held)

	startEventStream(w, rc)

	// Frame writes carry a deadline so a vanished client cannot leave writes buffering forever; test doubles skip it.
	deadline := h.world.writeDeadline()
	setDeadline := func() {
		if deadline <= 0 {
			return
		}
		_ = rc.SetWriteDeadline(time.Now().Add(deadline))
	}
	writeWithDeadline := func(p []byte) (int, error) {
		setDeadline()
		return w.Write(p)
	}

	// The loop flushes once per batch of frames, never holding a frame past its batch.
	_ = s.loop(ctx, c, prelude, writerFunc(writeWithDeadline), func() {
		setDeadline()
		_ = rc.Flush()
	})
}

func (h *streamHandler) resyncOnly(w http.ResponseWriter, rc *http.ResponseController, reason string) {
	startEventStream(w, rc)
	_ = markup.WriteStrings(w, "id: 1\nevent: tc\ndata: {\"kind\":\"resync\",\"reason\":\"", reason, "\"}\n\n")
	_ = rc.Flush()
}

// startEventStream sends the event-stream headers and flushes them.
func startEventStream(w http.ResponseWriter, rc *http.ResponseController) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()
}

// canFlush reports whether w or a writer it unwraps to is an http.Flusher, the chain ResponseController follows.
// Checked before any work so a writer that cannot stream gets its 500 with no session created.
func canFlush(w http.ResponseWriter) bool {
	for {
		if _, ok := w.(http.Flusher); ok {
			return true
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return false
		}
		w = u.Unwrap()
	}
}

// parseHeld reads "topic:ver,topic:ver"; a malformed pair is skipped, and a missing version reads as -1 (none).
func parseHeld(raw string) map[string]int64 {
	if raw == "" {
		return nil
	}
	out := map[string]int64{}
	for pair := range strings.SplitSeq(raw, ",") {
		topic, ver, _ := strings.Cut(pair, ":")
		if checkTopic(topic) != nil {
			continue
		}
		n, err := strconv.ParseInt(ver, 10, 64)
		if err != nil || n < 0 {
			n = -1
		}
		out[topic] = n
	}
	return out
}
