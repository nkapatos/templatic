package live

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRefusedAdmitAnswersAResyncNotAStatus(t *testing.T) {
	w := NewWorld(WithResumeGrace(0), WithAdmit(func(*http.Request, map[string]string) bool { return false }))
	h := &streamHandler{world: w}
	req := httptest.NewRequest("GET", "/live/stream?t="+url.QueryEscape(tokenFor(w, "pp1")), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200: a refusal must reach the runtime as a frame", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("content type %q, want text/event-stream", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"reason":"refused"`) {
		t.Fatalf("body %q, want a resync naming refused", body)
	}
}

func TestAdmittedConnectDoesNotResync(t *testing.T) {
	w := NewWorld(WithResumeGrace(0), WithAdmit(func(*http.Request, map[string]string) bool { return true }))
	h := &streamHandler{world: w}
	req := httptest.NewRequest("GET", "/live/stream?t="+url.QueryEscape(tokenFor(w, "pp1")), nil)
	ctx, cancel := context.WithCancel(req.Context())
	cancel()
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if body := rec.Body.String(); strings.Contains(body, `"reason":"refused"`) {
		t.Fatalf("an admitted connect answered %q", body)
	}
}
