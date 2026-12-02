package live

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFormRedirectAnswersHeaderToRuntime(t *testing.T) {
	h := FormRedirect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/room/1", http.StatusSeeOther)
	}))
	req := httptest.NewRequest("POST", "/room", nil)
	req.Header.Set(FormRequestHeader, "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if got := rec.Header().Get(RedirectHeader); got != "/room/1" {
		t.Fatalf("%s %q, want /room/1", RedirectHeader, got)
	}
	if got := rec.Header().Get("Location"); got != "" {
		t.Fatalf("Location %q, want it removed", got)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("body %q, want empty", rec.Body.String())
	}
}

func TestFormRedirectLeavesPlainPostToTheBrowser(t *testing.T) {
	h := FormRedirect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/room/1", http.StatusSeeOther)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/room", nil))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/room/1" {
		t.Fatalf("Location %q, want /room/1", got)
	}
	if got := rec.Header().Get(RedirectHeader); got != "" {
		t.Fatalf("%s %q, want none", RedirectHeader, got)
	}
}

func TestFormRedirectPassesOtherAnswersThrough(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		body   string
	}{
		{"no content", http.StatusNoContent, ""},
		{"fragment", http.StatusOK, "<p>bad field</p>"},
		{"refused", http.StatusBadRequest, "bad field"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := FormRedirect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				if c.body != "" {
					_, _ = w.Write([]byte(c.body))
				}
			}))
			req := httptest.NewRequest("POST", "/room", nil)
			req.Header.Set(FormRequestHeader, "1")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.status || rec.Body.String() != c.body {
				t.Fatalf("got %d %q, want %d %q", rec.Code, rec.Body.String(), c.status, c.body)
			}
		})
	}
}
