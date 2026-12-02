package live

import (
	"strings"
	"sync"
	"testing"
	"time"
)

type lifecycle struct {
	mu  sync.Mutex
	log []string
}

func (l *lifecycle) add(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.log = append(l.log, s)
}

func (l *lifecycle) get() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.log, ",")
}

func trackLifecycle(w *World) *lifecycle {
	l := &lifecycle{}
	w.OnConnect(func(*Session) { l.add("connect") })
	w.OnResume(func(*Session) { l.add("resume") })
	w.OnDisconnect(func(*Session) { l.add("disconnect") })
	return l
}

func sessionOf(w *World, sid string) *Session {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.sessions[sid]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func drop(t *testing.T, w *World, sid string, st *stream) {
	t.Helper()
	st.Close()
	s := sessionOf(w, sid)
	if s == nil {
		return
	}
	waitFor(t, "session to detach", func() bool { return !s.Attached() })
}

func readUntilReady(t *testing.T, st *stream) []string {
	t.Helper()
	var out []string
	for {
		f, ok := st.next(t, 2*time.Second)
		if !ok {
			t.Fatalf("ready never arrived; got %q", out)
		}
		if f == "" || strings.Contains(f, `"kind":"resync"`) {
			t.Fatalf("stream ended (EOF/resync) before ready; got %q", out)
		}
		out = append(out, f)
		if strings.Contains(f, `"kind":"ready"`) {
			return out
		}
	}
}

func count(frames []string, sub string) int {
	n := 0
	for _, f := range frames {
		if strings.Contains(f, sub) {
			n++
		}
	}
	return n
}

var reconnectHeader = map[string]string{"Last-Event-ID": "3"}

func TestTornStreamCatchesUpACollection(t *testing.T) {
	w := NewWorld(WithResumeGrace(5 * time.Second))
	c := rows(w, "drops.list")
	ts := serveWorld(t, w)
	a := openStreamQuery(t, ts, "p4", "c=drops.list:0", nil)
	readUntilReady(t, a)
	drop(t, w, "p4", a)
	if err := c.Upsert(row{"d1", "missed"}); err != nil {
		t.Fatal(err)
	}
	b := openStreamQuery(t, ts, "p4", "c=drops.list:0", reconnectHeader)
	readUntilReady(t, b)
	f, ok := nextCollectionFrame(t, b, "drops.list")
	if !ok || f.Kind != "ops" || f.Ver != 1 || len(f.Ops) != 1 || f.Ops[0].K != "d1" {
		t.Fatalf("the op missed while detached must arrive after reattach: %+v ok=%v", f, ok)
	}
}

func TestGraceExpiryRetiresAndResyncs(t *testing.T) {
	w := NewWorld(WithResumeGrace(60 * time.Millisecond))
	life := trackLifecycle(w)
	ts := serveWorld(t, w)
	a := openStream(t, ts, "p5")
	readUntilReady(t, a)
	drop(t, w, "p5", a)
	if got := life.get(); got != "connect" {
		t.Fatalf("OnDisconnect fired on the drop, not at expiry: %s", got)
	}
	waitFor(t, "grace expiry", func() bool { return sessionOf(w, "p5") == nil })
	waitFor(t, "OnDisconnect", func() bool { return life.get() == "connect,disconnect" })

	b := openStreamWithHeaders(t, ts, "p5", reconnectHeader)
	f, ok := b.next(t, 2*time.Second)
	if !ok || !strings.Contains(f, `"kind":"resync"`) {
		t.Fatalf("late reconnect must resync, got %q ok=%v", f, ok)
	}
	if sessionOf(w, "p5") != nil || life.get() != "connect,disconnect" {
		t.Fatalf("a resync answer must not create a session: %s", life.get())
	}
}

func TestReattachCancelsGraceTimer(t *testing.T) {
	w := NewWorld(WithResumeGrace(80 * time.Millisecond))
	life := trackLifecycle(w)
	ts := serveWorld(t, w)
	a := openStream(t, ts, "p6")
	readUntilReady(t, a)
	drop(t, w, "p6", a)
	b := openStreamWithHeaders(t, ts, "p6", reconnectHeader)
	readUntilReady(t, b)
	time.Sleep(250 * time.Millisecond)
	if sessionOf(w, "p6") == nil || !sessionOf(w, "p6").Attached() {
		t.Fatalf("reattached session was retired by the stale timer (%s)", life.get())
	}
	if strings.Contains(life.get(), "disconnect") {
		t.Fatalf("OnDisconnect fired for a live session: %s", life.get())
	}
}

func TestZeroGraceReconnectResyncs(t *testing.T) {
	w := NewWorld(WithResumeGrace(0))
	life := trackLifecycle(w)
	ts := serveWorld(t, w)
	a := openStream(t, ts, "p7")
	readUntilReady(t, a)
	a.Close()
	waitFor(t, "immediate retirement", func() bool { return life.get() == "connect,disconnect" })
	b := openStreamWithHeaders(t, ts, "p7", reconnectHeader)
	if f, ok := b.next(t, 2*time.Second); !ok || !strings.Contains(f, `"kind":"resync"`) {
		t.Fatalf("grace 0 reconnect must resync: %q", f)
	}
	if life.get() != "connect,disconnect" {
		t.Fatalf("reconnect created a session: %s", life.get())
	}
}

func TestDetachedOfferDropsNonSwaps(t *testing.T) {
	w := NewWorld(WithResumeGrace(5 * time.Second))
	ts := serveWorld(t, w)
	a := openStream(t, ts, "p10")
	readUntilReady(t, a)
	s := sessionOf(w, "p10")
	drop(t, w, "p10", a)
	for i := 0; i < 5000; i++ {
		s.offer(event{kind: KindCell, topic: "tick", body: []byte(`{"v":1}`)})
		s.offer(event{kind: KindOps, topic: "list", body: []byte(`{"ver":1,"ops":[]}`)})
	}
	s.mu.Lock()
	n := len(s.cache)
	s.mu.Unlock()
	if n != 0 {
		t.Fatalf("detached cache holds %d non-swap entries", n)
	}
}
