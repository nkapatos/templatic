package live

import (
	"context"
	"io"
	"testing"

	"github.com/a-h/templ"
)

func TestSwapRejectsNilAndValidatesTopic(t *testing.T) {
	w := NewWorld()
	s := newTestSession(t, w, "sf")
	if err := w.Swap(s, "panel", nil); err == nil {
		t.Fatal("expected error for nil component")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on malformed topic")
		}
	}()
	markup := templ.ComponentFunc(func(_ context.Context, _ io.Writer) error { return nil })
	_ = w.Swap(s, "bad topic!", markup)
}

func newTestSession(t *testing.T, w *World, sid string) *Session {
	s := &Session{sid: sid, world: w, conn: newConn(func() {})}
	w.mu.Lock()
	w.sessions[sid] = s
	w.mu.Unlock()
	t.Cleanup(func() {
		w.mu.Lock()
		delete(w.sessions, sid)
		w.mu.Unlock()
	})
	return s
}
