package live

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nkapatos/templatic/internal/form"
)

type noteIn struct {
	Title string `json:"title"`
}

func formReqJS(sid, submit string, vals url.Values) *http.Request {
	if vals == nil {
		vals = url.Values{}
	}
	if submit != "" {
		vals.Set(form.SubmitField, submit)
	}
	r := httptest.NewRequest(http.MethodPost, "/notes", strings.NewReader(vals.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set(SidHeader, sid)
	r.Header.Set(FormHeader, "1")
	return r
}

func liveWorld(t *testing.T, sid string, fn func(*Session, noteIn) (any, error)) (*World, *httptest.Server, *Command[noteIn]) {
	t.Helper()
	w := NewWorld()
	cmd := NewCommand[noteIn]("note.add")
	cmd.Handle(w, fn)
	ts := serveWorld(t, w)
	st := openStream(t, ts, sid)
	t.Cleanup(func() { st.Close() })
	st.discardUntilReady(t)
	return w, ts, cmd
}

func TestFormRepeatAnswersFirstOutcome(t *testing.T) {
	w, _, cmd := liveWorld(t, "s1", func(*Session, noteIn) (any, error) { return nil, nil })
	var runs atomic.Int32
	cmd.Handle(w, func(*Session, noteIn) (any, error) { runs.Add(1); return nil, nil })
	h := cmd.Form(w, nil)
	id := w.mintSubmit("s1")
	first := httptest.NewRecorder()
	h.ServeHTTP(first, formReqJS("s1", id, url.Values{"title": {"a"}}))
	repeat := httptest.NewRecorder()
	h.ServeHTTP(repeat, formReqJS("s1", id, url.Values{"title": {"a"}}))
	if runs.Load() != 1 || first.Code != http.StatusNoContent || repeat.Code != first.Code {
		t.Fatalf("runs %d: %d / %d", runs.Load(), first.Code, repeat.Code)
	}
	next := first.Header().Get(SubmitHeader)
	if c, ok := w.verifySubmit(next); !ok || c.SID != "s1" || next == id {
		t.Fatalf("fresh id %q", next)
	}
	h.ServeHTTP(httptest.NewRecorder(), formReqJS("s1", next, url.Values{"title": {"a"}}))
	if runs.Load() != 2 {
		t.Fatalf("fresh id must run again: %d", runs.Load())
	}
}

func TestFormFailureReleasesID(t *testing.T) {
	w, _, cmd := liveWorld(t, "s1", func(*Session, noteIn) (any, error) { return nil, nil })
	var runs atomic.Int32
	cmd.Handle(w, func(*Session, noteIn) (any, error) {
		if runs.Add(1) == 1 {
			return nil, errors.New("store down")
		}
		return nil, nil
	})
	h := cmd.Form(w, nil)
	id := w.mintSubmit("s1")
	first := httptest.NewRecorder()
	h.ServeHTTP(first, formReqJS("s1", id, nil))
	retry := httptest.NewRecorder()
	h.ServeHTTP(retry, formReqJS("s1", id, nil))
	if first.Code != http.StatusInternalServerError || retry.Code != http.StatusNoContent || runs.Load() != 2 {
		t.Fatalf("first %d, retry %d, runs %d", first.Code, retry.Code, runs.Load())
	}
}

func TestSubmitIDIsBoundToItsSession(t *testing.T) {
	w, _, cmd := liveWorld(t, "s1", func(*Session, noteIn) (any, error) { return nil, nil })
	var runs atomic.Int32
	cmd.Handle(w, func(*Session, noteIn) (any, error) { runs.Add(1); return nil, nil })
	h := cmd.Form(w, nil)
	other := w.mintSubmit("s2")
	h.ServeHTTP(httptest.NewRecorder(), formReqJS("s1", other, nil))
	h.ServeHTTP(httptest.NewRecorder(), formReqJS("s1", other, nil))
	h.ServeHTTP(httptest.NewRecorder(), formReqJS("s1", "forged.id", nil))
	if runs.Load() != 3 {
		t.Fatalf("runs %d", runs.Load())
	}
}

func TestSubmitIDIsNotAPageToken(t *testing.T) {
	w := NewWorld()
	if _, err := w.verifyToken(w.mintSubmit("s1")); err == nil {
		t.Fatal("submission id verified as a page token")
	}
	if _, ok := w.verifySubmit(tokenFor(w, "s1")); ok {
		t.Fatal("page token verified as a submission id")
	}
}

func TestSubmitFieldIsNotInput(t *testing.T) {
	got, err := NewCommand[noteIn]("note.add").Decode(formReq(url.Values{"title": {"a"}, form.SubmitField: {"x"}}))
	if err != nil || got.Title != "a" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestFormNativeRepeatAfterRuntimeRunReturnsToPage(t *testing.T) {
	w, _, cmd := liveWorld(t, "s1", func(*Session, noteIn) (any, error) { return nil, nil })
	var runs atomic.Int32
	cmd.Handle(w, func(*Session, noteIn) (any, error) { runs.Add(1); return nil, nil })
	h := cmd.Form(w, nil)
	id := w.mintSubmit("s1")
	h.ServeHTTP(httptest.NewRecorder(), formReqJS("s1", id, url.Values{"title": {"a"}}))
	rec := httptest.NewRecorder()
	r := formReqNative(id, "http://example.com/inbox?x=1")
	h.ServeHTTP(rec, r)
	if runs.Load() != 1 || rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/inbox?x=1" {
		t.Fatalf("runs %d: %d %q", runs.Load(), rec.Code, rec.Header().Get("Location"))
	}
}

func TestFormNativeRepeatAfterRuntimeRedirectUsesDestination(t *testing.T) {
	w, _, cmd := liveWorld(t, "s1", func(*Session, noteIn) (any, error) { return nil, nil })
	var runs atomic.Int32
	cmd.Handle(w, func(*Session, noteIn) (any, error) {
		runs.Add(1)
		return Redirect("/notes/42"), nil
	})
	h := cmd.Form(w, nil)
	id := w.mintSubmit("s1")
	js := httptest.NewRecorder()
	h.ServeHTTP(js, formReqJS("s1", id, nil))
	native := httptest.NewRecorder()
	h.ServeHTTP(native, formReqNative(id, "http://example.com/notes/new"))
	if js.Code != http.StatusOK || native.Code != http.StatusSeeOther ||
		native.Header().Get("Location") != "/notes/42" || runs.Load() != 1 {
		t.Fatalf("runtime %d, native %d %q, runs %d", js.Code, native.Code, native.Header().Get("Location"), runs.Load())
	}
}

func formReqNative(id, referer string) *http.Request {
	r := formReq(url.Values{"title": {"a"}, form.SubmitField: {id}})
	if referer != "" {
		r.Header.Set("Referer", referer)
	}
	return r
}

func TestFormDoubleSubmitRunsOnce(t *testing.T) {
	w := NewWorld()
	var runs atomic.Int32
	cmd := NewCommand[noteIn]("note.add")
	cmd.Handle(w, func(*Session, noteIn) (any, error) {
		runs.Add(1)
		time.Sleep(50 * time.Millisecond)
		return At("/notes/1"), nil
	})
	h := cmd.Form(w, nil)
	id := w.mintSubmit("s1")
	var wg sync.WaitGroup
	recs := []*httptest.ResponseRecorder{httptest.NewRecorder(), httptest.NewRecorder()}
	for _, rec := range recs {
		wg.Add(1)
		go func() { defer wg.Done(); h.ServeHTTP(rec, formReqNative(id, "")) }()
	}
	wg.Wait()
	for _, rec := range recs {
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/notes/1" {
			t.Fatalf("%d %q", rec.Code, rec.Header().Get("Location"))
		}
	}
	if runs.Load() != 1 {
		t.Fatalf("runs %d", runs.Load())
	}
}

func TestFormRefusedInputReleasesID(t *testing.T) {
	w := NewWorld()
	var runs atomic.Int32
	cmd := NewCommand[noteIn]("note.add")
	cmd.Handle(w, func(*Session, noteIn) (any, error) {
		if runs.Add(1) == 1 {
			return nil, Invalid("title", "taken")
		}
		return At("/"), nil
	})
	h := cmd.Form(w, nil)
	id := w.mintSubmit("s1")
	for _, want := range []int{http.StatusBadRequest, http.StatusSeeOther} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, formReqNative(id, ""))
		if rec.Code != want {
			t.Fatalf("got %d want %d", rec.Code, want)
		}
	}
}
