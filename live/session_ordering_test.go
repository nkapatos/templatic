package live

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a-h/templ"
)

// gateWriter holds stream writes until the test opens it, so a test can fill the session's inbox deterministically.
type gateWriter struct {
	http.ResponseWriter
	mu        sync.Mutex
	holding   bool
	release   chan struct{}
	entered   chan struct{}
	enterOnce sync.Once
}

func newGateWriter(w http.ResponseWriter, hold bool) *gateWriter {
	g := &gateWriter{ResponseWriter: w, release: make(chan struct{}), entered: make(chan struct{})}
	if hold {
		g.holding = true
	} else {
		close(g.release)
	}
	return g
}

func (g *gateWriter) Write(p []byte) (int, error) {
	g.mu.Lock()
	holding, release, entered := g.holding, g.release, g.entered
	g.mu.Unlock()
	if holding {
		g.enterOnce.Do(func() { close(entered) })
		<-release
	}
	return g.ResponseWriter.Write(p)
}

func (g *gateWriter) Flush() {
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gateWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gateWriter) hold() {
	g.mu.Lock()
	g.holding = true
	g.release = make(chan struct{})
	g.entered = make(chan struct{})
	g.enterOnce = sync.Once{}
	g.mu.Unlock()
}

func (g *gateWriter) open() {
	g.mu.Lock()
	if g.holding {
		g.holding = false
		close(g.release)
	}
	g.mu.Unlock()
}

func (g *gateWriter) blocked() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.entered
}

// serveGatedWorld mounts w behind a wrapper that gates every stream's first writer.
func serveGatedWorld(t *testing.T, w *World, holdFirst bool) (*httptest.Server, <-chan *gateWriter) {
	t.Helper()
	mux := http.NewServeMux()
	w.Mount(mux, "/live")
	gates := make(chan *gateWriter, 8)
	ts := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live/stream" {
			g := newGateWriter(rw, holdFirst)
			gates <- g
			mux.ServeHTTP(g, r)
			return
		}
		mux.ServeHTTP(rw, r)
	}))
	t.Cleanup(ts.Close)
	return ts, gates
}

func openGatedStream(t *testing.T, ts *httptest.Server, w *World, sid, extra string) *stream {
	t.Helper()
	token := w.signClaims(tokenClaims{SID: sid, Issued: w.clock().Unix()})
	q := "t=" + url.QueryEscape(token)
	if extra != "" {
		q += "&" + extra
	}
	req, err := http.NewRequest("GET", ts.URL+"/live/stream?"+q, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	t.Cleanup(func() { resp.Body.Close() })
	sc := newStreamScanner(resp.Body)
	return &stream{body: resp.Body, sc: sc}
}

func newStreamScanner(body io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	return sc
}

func TestLateOlderCellPublishIsNotSent(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	cell := NewCell(w, "late.cell", 0)
	marker := NewCell(w, "marker.cell", 0)
	ts, gates := serveGatedWorld(t, w, false)
	st := openGatedStream(t, ts, w, "late-pub", "c=late.cell,marker.cell")
	<-gates
	readUntilReady(t, st)

	cell.Set(2)
	f, ok := nextCellFrame(t, st, "late.cell", 2*time.Second)
	if !ok || !strings.Contains(f, `"v":2`) {
		t.Fatalf("newer cell publish: %q ok=%v", f, ok)
	}
	sessionOf(w, "late-pub").offer(event{
		kind: KindCell, topic: "late.cell", body: []byte(`{"v":1}`), version: 1,
	})
	marker.Set(1)
	deadline := time.Now().Add(2 * time.Second)
	for {
		f, ok := st.next(t, time.Until(deadline))
		if !ok {
			t.Fatal("marker publish never arrived")
		}
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"late.cell"`) {
			t.Fatalf("an older publish after a newer one must not be sent: %q", f)
		}
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"marker.cell"`) {
			break
		}
	}
}

func TestSnapshotBeatsOlderQueuedPublish(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	cell := NewCell(w, "snap.cell", "")
	cell.Set("old") // version 1
	cell.Set("new") // version 2
	ts, gates := serveGatedWorld(t, w, true)
	st := openGatedStream(t, ts, w, "snap", "c=snap.cell")
	g := <-gates
	<-g.blocked()
	s := sessionOf(w, "snap")
	if s == nil || !s.Attached() {
		t.Fatal("stream attached before its token write blocked")
	}
	s.offer(event{kind: KindCell, topic: "snap.cell", body: []byte(`{"v":"old"}`), version: 1})
	g.open()

	frames := readUntilReady(t, st)
	foundNew := false
	for _, f := range frames {
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"snap.cell"`) {
			if strings.Contains(f, `"old"`) {
				t.Fatalf("older queued publish beat the snapshot: %q", f)
			}
			if strings.Contains(f, `"new"`) {
				foundNew = true
			}
		}
	}
	if !foundNew {
		t.Fatalf("initial snapshot did not carry version 2: %q", frames)
	}
	cell.Set("newer") // version 3
	if f, ok := nextCellFrame(t, st, "snap.cell", 2*time.Second); !ok || !strings.Contains(f, `"v":"newer"`) {
		t.Fatalf("queued older publish leaked after ready: %q ok=%v", f, ok)
	}
}

func TestTwoRedrawsOlderPublishedLast(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	w.Region("draw", func() templ.Component {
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
	ts := serveWorld(t, w)
	st := openStreamQuery(t, ts, "redraw", "c=draw", nil)
	readUntilReady(t, st)

	doneA := make(chan error, 1)
	go func() { doneA <- w.Redraw("draw") }()
	<-started
	if err := w.Redraw("draw"); err != nil {
		t.Fatal(err)
	}
	if f, ok := nextSwapFrame(t, st, "draw", 2*time.Second); !ok || !strings.Contains(f, "<p>2</p>") {
		t.Fatalf("newer redraw frame: %q ok=%v", f, ok)
	}
	close(release)
	if err := <-doneA; err != nil {
		t.Fatal(err)
	}
	if err := w.Redraw("draw"); err != nil {
		t.Fatal(err)
	}
	f, ok := nextSwapFrame(t, st, "draw", 2*time.Second)
	if !ok || !strings.Contains(f, "<p>3</p>") {
		t.Fatalf("older redraw leaked or newer redraw missing: %q ok=%v", f, ok)
	}
}

func TestPendingValueWinsOverSlotOriginal(t *testing.T) {
	w := NewWorld()
	s := newTestSession(t, w, "pending")
	s.useAll = true
	mk := func(v uint64) event {
		return event{kind: KindCell, topic: "p", body: []byte(fmt.Sprintf(`{"v":%d}`, v)), version: v}
	}
	for _, v := range []uint64{1, 2, 3, 2} {
		s.offer(mk(v))
	}
	first := <-s.conn.inbox
	if got := s.take(s.conn, first); got.version != 3 {
		t.Fatalf("take returned version %d, want pending 3", got.version)
	}
	s.mu.Lock()
	pending := len(s.conn.pending)
	s.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending slot left behind: %d entries", pending)
	}
}

func TestStalledWriterHoldsOneSlotPerCellTopic(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	cell := NewCell(w, "tick", 0)
	ts, gates := serveGatedWorld(t, w, true)
	st := openGatedStream(t, ts, w, "stall-one", "c=tick")
	g := <-gates
	<-g.blocked()
	for i := 1; i <= 10_000; i++ {
		cell.Set(i)
	}
	g.open()

	frames := readUntilReady(t, st)
	last := ""
	for _, f := range frames {
		if strings.Contains(f, `"kind":"resync"`) {
			t.Fatalf("one cell topic overflowed the inbox: %q", f)
		}
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"tick"`) {
			last = f
		}
	}
	if !strings.Contains(last, `"v":10000`) {
		t.Fatalf("last cell frame = %q, want version 10000", last)
	}
}

func TestStalledWriterOverflowsOnManyTopics(t *testing.T) {
	const n = inboxSize + 1
	topics := make([]string, n)
	for i := range topics {
		topics[i] = fmt.Sprintf("t%d", i)
	}
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	ts, gates := serveGatedWorld(t, w, true)
	st := openGatedStream(t, ts, w, "stall-many", "c="+strings.Join(topics, ","))
	g := <-gates
	<-g.blocked()
	for i, topic := range topics {
		NewCell(w, topic, 0).Set(i + 1)
	}
	g.open()

	readUntilReady(t, st)
	for {
		f, ok := st.next(t, 2*time.Second)
		if !ok {
			t.Fatal("stream ended without a resync frame")
		}
		if strings.Contains(f, `"kind":"resync"`) {
			if !strings.Contains(f, `"reason":"overflow"`) {
				t.Fatalf("resync reason = %q, want overflow", f)
			}
			return
		}
	}
}

func TestStalledWriterKeepsOpsInOrder(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	c := rows(w, "ops")
	ts, gates := serveGatedWorld(t, w, false)
	st := openGatedStream(t, ts, w, "ops-order", "c=ops:0")
	readUntilReady(t, st)
	g := <-gates
	g.hold()
	if err := c.Upsert(row{ID: "0"}); err != nil {
		t.Fatal(err)
	}
	<-g.blocked()
	for i := 1; i < 20; i++ {
		if err := c.Upsert(row{ID: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	g.open()

	var keys []string
	for len(keys) < 20 {
		f, ok := st.next(t, 2*time.Second)
		if !ok {
			t.Fatalf("stream stopped after %d ops: %v", len(keys), keys)
		}
		if strings.Contains(f, `"kind":"resync"`) || !strings.Contains(f, `"kind":"ops"`) {
			continue
		}
		df := decodeFrame(t, f)
		for _, op := range df.Ops {
			keys = append(keys, op.K)
		}
	}
	for i, k := range keys {
		if k != fmt.Sprint(i) {
			t.Fatalf("ops order %v: item %d = %q, want %d", keys, i, k, i)
		}
	}
}

func TestStalledWriterOverflowsUnmergedOpsWithResync(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	c := rows(w, "ops")
	ts, gates := serveGatedWorld(t, w, false)
	st := openGatedStream(t, ts, w, "ops-over", "c=ops:0")
	readUntilReady(t, st)
	g := <-gates
	g.hold()
	if err := c.Upsert(row{ID: "0"}); err != nil {
		t.Fatal(err)
	}
	<-g.blocked()
	for i := 1; i < inboxSize+50; i++ {
		if err := c.Upsert(row{ID: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	g.open()

	for {
		f, ok := st.next(t, 2*time.Second)
		if !ok {
			t.Fatal("stream ended without a resync frame")
		}
		if strings.Contains(f, `"kind":"resync"`) {
			if !strings.Contains(f, `"reason":"overflow"`) {
				t.Fatalf("resync reason = %q, want overflow", f)
			}
			return
		}
	}
}

func nextCellFrame(t *testing.T, st *stream, topic string, timeout time.Duration) (string, bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		f, ok := st.next(t, time.Until(deadline))
		if !ok {
			return "", false
		}
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"`+topic+`"`) {
			return f, true
		}
	}
}

func nextSwapFrame(t *testing.T, st *stream, topic string, timeout time.Duration) (string, bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		f, ok := st.next(t, time.Until(deadline))
		if !ok {
			return "", false
		}
		if strings.Contains(f, `"kind":"swap"`) && strings.Contains(f, `"topic":"`+topic+`"`) {
			return f, true
		}
	}
}
