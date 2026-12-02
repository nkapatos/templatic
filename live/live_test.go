package live

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRedrawUnknownRegionErrors(t *testing.T) {
	w := NewWorld()
	if err := w.Redraw("nope"); err == nil {
		t.Fatal("expected error for unknown region")
	}
}

func TestCommandsReturnResultPayloads(t *testing.T) {
	w := NewWorld()
	w.Command("chat.nudge", func(s *Session, args Args) (any, error) {
		return nil, nil
	})
	w.Command("note.save", func(s *Session, args Args) (any, error) {
		var in struct {
			Version int `json:"expectedVersion"`
		}
		if err := args.Into(&in); err != nil {
			return nil, err
		}
		return map[string]any{"version": in.Version + 1, "conflict": false}, nil
	})

	ts := serveWorld(t, w)
	r := openStream(t, ts, "res-sid")
	defer r.Close()
	r.discardUntilReady(t)

	resp := postCommand(t, ts, "res-sid", "chat.nudge", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("nil result must stay 204, got %d", resp.StatusCode)
	}

	resp = postCommand(t, ts, "res-sid", "note.save", jsontext.Value(`{"expectedVersion":3}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("result dispatch must be 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("result envelope %s: %v", body, err)
	}
	if want := (map[string]any{"version": 4.0, "conflict": false}); !reflect.DeepEqual(env.Result, want) {
		t.Fatalf("expected result %v, got %s", want, body)
	}
}

func TestAtDeclaresPushURL(t *testing.T) {
	w := NewWorld()
	w.Command("daily.open", func(s *Session, args Args) (any, error) {
		return At("/daily/2026-01-05"), nil
	})
	w.Command("note.open", func(s *Session, args Args) (any, error) {
		return At("/workspace/nt-carry"), nil
	})

	ts := serveWorld(t, w)
	r := openStream(t, ts, "at-sid")
	defer r.Close()
	r.discardUntilReady(t)

	resp := postCommand(t, ts, "at-sid", "daily.open", jsontext.Value(`{"day":"2026-01-05"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("At dispatch must be 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"url":"/daily/2026-01-05"}`
	if strings.TrimSpace(string(body)) != want {
		t.Fatalf("expected url envelope %s, got %s", want, string(body))
	}

	resp = postCommand(t, ts, "at-sid", "note.open", nil)
	body, _ = io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"/workspace/nt-carry"`) {
		t.Fatalf("note.open url missing: %s", string(body))
	}
	if got := sessionOf(w, "at-sid").URL(); got.Path != "/workspace/nt-carry" {
		t.Fatalf("Session.URL() must follow At, got %v", got)
	}
}

func TestAtRejectsNonRelativeURL(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("At must panic on an absolute URL (client-side push of a cross-origin address is forbidden by construction)")
		}
	}()
	_ = At("https://evil.example/daily")
}

func TestAtRejectsSchemelessHost(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("At must panic on scheme// host forms")
		}
	}()
	_ = At("//evil.example/daily")
}

func TestCommandsRejectUnknownSession(t *testing.T) {
	w := NewWorld()
	ts := serveWorld(t, w)
	resp := postCommand(t, ts, "missing", "act", jsontext.Value(`{}`))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for unknown session, got %d", resp.StatusCode)
	}
}

func TestCommandsRejectUnknownAction(t *testing.T) {
	w := NewWorld()
	ts := serveWorld(t, w)
	r := openStream(t, ts, "act-sid")
	defer r.Close()
	r.discardUntilReady(t)
	resp := postCommand(t, ts, "act-sid", "nope", jsontext.Value(`{}`))
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown action, got %d", resp.StatusCode)
	}
}

func TestTopicValidation(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on malformed topic")
		}
	}()
	w := NewWorld()
	NewCell(w, "bad topic!", 0)
	_ = w
}

func serveWorld(t *testing.T, w *World) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	w.Mount(mux, "/live")
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	servedWorlds.Store(ts.URL, w)
	t.Cleanup(func() {
		servedWorlds.Delete(ts.URL)
		// A closed world's address can be reused, and its cached tokens with it: never serve them again.
		prefix := fmt.Sprintf("%p/", w)
		testTokens.Range(func(k, _ any) bool {
			if strings.HasPrefix(k.(string), prefix) {
				testTokens.Delete(k)
			}
			return true
		})
	})
	return ts
}

var (
	servedWorlds sync.Map
	testTokens   sync.Map
)

func tokenFor(w *World, sid string) string {
	key := fmt.Sprintf("%p/%s", w, sid)
	if tok, ok := testTokens.Load(key); ok {
		return tok.(string)
	}
	payload, err := json.Marshal(tokenClaims{SID: sid, Issued: w.clock().Unix()})
	if err != nil {
		panic(err)
	}
	tok, _ := testTokens.LoadOrStore(key, w.sign(payload))
	return tok.(string)
}

type stream struct {
	body io.Closer
	sc   *bufio.Scanner
}

func (s *stream) Close() { _ = s.body.Close() }

func openStream(t *testing.T, ts *httptest.Server, sid string) *stream {
	t.Helper()
	return openStreamWithHeaders(t, ts, sid, nil)
}

func openStreamWithHeaders(t *testing.T, ts *httptest.Server, sid string, headers map[string]string) *stream {
	t.Helper()
	return openStreamQuery(t, ts, sid, "", headers)
}

// openStreamQuery opens sid's stream with extra appended to the query, such as "c=feed:3".
func openStreamQuery(t *testing.T, ts *httptest.Server, sid, extra string, headers map[string]string) *stream {
	t.Helper()
	wv, _ := servedWorlds.Load(ts.URL)
	wOf := wv.(*World)
	q := "t=" + url.QueryEscape(tokenFor(wOf, sid))
	if extra != "" {
		q += "&" + extra
	}
	req, err := http.NewRequest("GET", ts.URL+"/live/stream?"+q, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	t.Cleanup(func() { resp.Body.Close() })
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	return &stream{body: resp.Body, sc: sc}
}

func (s *stream) next(t *testing.T, timeout time.Duration) (string, bool) {
	t.Helper()
	type res struct {
		frame string
		ok    bool
	}
	ch := make(chan res, 1)
	go func() {
		var lines []string
		for s.sc.Scan() {
			line := s.sc.Text()
			if line == "" {
				if len(lines) > 0 {
					ch <- res{strings.Join(lines, "\n"), true}
					return
				}
				continue
			}
			lines = append(lines, line)
		}
		ch <- res{"", s.sc.Err() == nil}
	}()
	select {
	case got := <-ch:
		return got.frame, got.ok
	case <-time.After(timeout):
		return "", false
	}
}

func (s *stream) discardUntilReady(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		frame, ok := s.next(t, time.Until(deadline))
		if !ok {
			t.Fatal("ready frame never arrived")
		}
		if strings.Contains(frame, `"kind":"ready"`) {
			return
		}
	}
}

func postCommand(t *testing.T, ts *httptest.Server, sid, action string, args jsontext.Value) *http.Response {
	t.Helper()
	payload := map[string]any{"sid": sid, "action": action}
	if args != nil {
		payload["args"] = args
	}
	buf, _ := json.Marshal(payload)
	resp, err := http.Post(ts.URL+"/live/commands", "application/json", strings.NewReader(string(buf)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}
