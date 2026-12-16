package livetest_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/live/livetest"
)

func TestRefreshLosesToSwapMadeWhileReadingItsModel(t *testing.T) {
	w := live.NewWorld()
	region := live.DeclareSessionRegion[string]("panel").Renders(func(v string) templ.Component {
		return text("<p>" + v + "</p>")
	})
	s := livetest.New(t, w)
	err := region.Refresh(w, func(s *live.Session) (string, bool) {
		if err := region.Swap(s, "newer"); err != nil {
			t.Errorf("swap in model: %v", err)
		}
		return "older", true
	})
	if err != nil {
		t.Fatal(err)
	}
	if swaps := s.Swaps("panel"); len(swaps) != 1 || swaps[0] != "<p>newer</p>" {
		t.Fatalf("swaps = %q, want only newer", swaps)
	}
	if last, ok := s.LastSwap("panel"); !ok || last != "<p>newer</p>" {
		t.Fatalf("last swap = %q ok=%v", last, ok)
	}
}

func TestDetachedCacheKeepsNewestSwapByStamp(t *testing.T) {
	w := live.NewWorld(live.WithResumeGrace(time.Second))
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	region := live.DeclareSessionRegion[string]("panel")
	region.Renders(func(v string) templ.Component {
		n := calls.Add(1)
		return templ.ComponentFunc(func(_ context.Context, buf io.Writer) error {
			if n == 1 {
				close(started)
				<-release
			}
			_, err := io.WriteString(buf, "<p>"+v+"</p>")
			return err
		})
	})
	s := livetest.New(t, w)
	s.Drop()

	doneA := make(chan error, 1)
	go func() { doneA <- region.Swap(s.Session, "older") }()
	<-started
	if err := region.Swap(s.Session, "newer"); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-doneA; err != nil {
		t.Fatal(err)
	}
	if !s.Resume() {
		t.Fatal("a dropped session within the grace must resume")
	}
	if swaps := s.Swaps("panel"); len(swaps) != 1 || swaps[0] != "<p>newer</p>" {
		t.Fatalf("resumed swaps = %q, want only newer", swaps)
	}
}

// parityStream reads the SSE stream frames of a real session for parity checks.
type parityStream struct {
	body io.Closer
	sc   *bufio.Scanner
}

func (p *parityStream) Close() { _ = p.body.Close() }

func (p *parityStream) next(t *testing.T, timeout time.Duration) (string, bool) {
	t.Helper()
	type res struct {
		frame string
		ok    bool
	}
	ch := make(chan res, 1)
	go func() {
		var lines []string
		for p.sc.Scan() {
			line := p.sc.Text()
			if line == "" {
				if len(lines) > 0 {
					ch <- res{strings.Join(lines, "\n"), true}
					return
				}
				continue
			}
			lines = append(lines, line)
		}
		ch <- res{"", false}
	}()
	select {
	case got := <-ch:
		return got.frame, got.ok
	case <-time.After(timeout):
		return "", false
	}
}

func openParityStream(t *testing.T, ts *httptest.Server, w *live.World, extra string) *parityStream {
	t.Helper()
	req := httptest.NewRequest("GET", "/", nil)
	token := w.PageToken(req)
	q := "t=" + url.QueryEscape(token)
	if extra != "" {
		q += "&" + extra
	}
	resp, err := http.Get(ts.URL + "/live/stream?" + q)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	t.Cleanup(func() { resp.Body.Close() })
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	return &parityStream{body: resp.Body, sc: sc}
}

func nextParityFrame(t *testing.T, st *parityStream, wantKind, wantTopic string) string {
	t.Helper()
	for {
		f, ok := st.next(t, 2*time.Second)
		if !ok {
			t.Fatalf("no %s frame for %s", wantKind, wantTopic)
		}
		if strings.Contains(f, `"kind":"`+wantKind+`"`) && strings.Contains(f, `"topic":"`+wantTopic+`"`) {
			return f
		}
	}
}

func streamSignature(t *testing.T, frame string) string {
	t.Helper()
	_, data, ok := strings.Cut(frame, "data: ")
	if !ok {
		t.Fatalf("frame without data: %q", frame)
	}
	var ev struct {
		Kind  string `json:"kind"`
		Topic string `json:"topic"`
		V     any    `json:"v"`
		HTML  string `json:"html"`
	}
	if err := json.Unmarshal([]byte(data), &ev); err != nil {
		t.Fatalf("frame %q: %v", data, err)
	}
	if ev.Kind == live.KindCell {
		return fmt.Sprintf("%s|%s|%v", ev.Kind, ev.Topic, ev.V)
	}
	return fmt.Sprintf("%s|%s|%s", ev.Kind, ev.Topic, ev.HTML)
}

func TestLivetestEventsMatchTheStream(t *testing.T) {
	w := live.NewWorld(live.WithCoalesceWindow(time.Millisecond))
	tick := live.NewCell(w, "tick", 0)
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	w.Region("panel", func() templ.Component {
		n := calls.Add(1)
		return templ.ComponentFunc(func(_ context.Context, buf io.Writer) error {
			if n == 1 {
				close(started)
				<-release
			}
			_, err := io.WriteString(buf, fmt.Sprintf("<p>%d</p>", n))
			return err
		})
	})
	mux := http.NewServeMux()
	w.Mount(mux, "/live")
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	st := openParityStream(t, ts, w, "c=tick,panel")
	for {
		f, ok := st.next(t, 2*time.Second)
		if !ok {
			t.Fatal("ready frame never arrived")
		}
		if strings.Contains(f, `"kind":"ready"`) {
			break
		}
	}
	lt := livetest.New(t, w)

	var streamLog, ltLog []string
	ltSeen := 0
	collectLt := func() {
		all := lt.Events()
		for _, ev := range all[ltSeen:] {
			var body struct {
				V    any    `json:"v"`
				HTML string `json:"html"`
			}
			if err := json.Unmarshal(ev.Body, &body); err != nil {
				t.Fatalf("livetest event %s %s: %v", ev.Kind, ev.Topic, err)
			}
			if ev.Kind == live.KindCell {
				ltLog = append(ltLog, fmt.Sprintf("%s|%s|%v", ev.Kind, ev.Topic, body.V))
			} else {
				ltLog = append(ltLog, fmt.Sprintf("%s|%s|%s", ev.Kind, ev.Topic, body.HTML))
			}
		}
		ltSeen = len(all)
	}

	tick.Set(1)
	streamLog = append(streamLog, streamSignature(t, nextParityFrame(t, st, live.KindCell, "tick")))
	collectLt()

	tick.Set(2)
	streamLog = append(streamLog, streamSignature(t, nextParityFrame(t, st, live.KindCell, "tick")))
	collectLt()

	doneA := make(chan error, 1)
	go func() { doneA <- w.Redraw("panel") }()
	<-started
	if err := w.Redraw("panel"); err != nil {
		t.Fatal(err)
	}
	streamLog = append(streamLog, streamSignature(t, nextParityFrame(t, st, live.KindSwap, "panel")))
	collectLt()
	close(release)
	if err := <-doneA; err != nil {
		t.Fatal(err)
	}
	// Let the older redraw reach both inboxes and be dropped by their latest filters.
	collectLt()

	tick.Set(3)
	streamLog = append(streamLog, streamSignature(t, nextParityFrame(t, st, live.KindCell, "tick")))
	collectLt()

	if len(streamLog) != len(ltLog) {
		t.Fatalf("stream events %v != livetest events %v", streamLog, ltLog)
	}
	for i := range streamLog {
		if streamLog[i] != ltLog[i] {
			t.Fatalf("event %d: stream %q != livetest %q", i, streamLog[i], ltLog[i])
		}
	}
	want := []string{"cell|tick|1", "cell|tick|2", "swap|panel|<p>2</p>", "cell|tick|3"}
	if strings.Join(streamLog, ",") != strings.Join(want, ",") {
		t.Fatalf("parity sequence = %v, want %v", streamLog, want)
	}
}
