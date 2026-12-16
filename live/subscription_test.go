package live

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a-h/templ"
)

func TestCollectionSubscribeFailureLeavesNoSubscription(t *testing.T) {
	w := NewWorld()
	c := NewCollection(w, "broken", func(r row) string { return r.ID }).Renders(func(row) templ.Component {
		return templ.ComponentFunc(func(context.Context, io.Writer) error { return errors.New("render failed") })
	})
	if err := c.Reset([]row{{ID: "a"}}); err == nil {
		t.Fatal("Reset with a failing renderer must report the error")
	}
	s := newTestSession(t, w, "broken-sub")
	if err := s.subscribeCollections(map[string]int64{"broken": 0}); err == nil {
		t.Fatal("subscription needing a failed reset must report the error")
	}
	if n := w.subscriberCount("broken"); n != 0 {
		t.Fatalf("failed subscribe left %d subscribers", n)
	}
	w.mu.RLock()
	_, tracked := w.sessionSubs[s]
	w.mu.RUnlock()
	if tracked {
		t.Fatal("failed subscribe left a session subscription entry")
	}
}

func TestCollectionSubscribeRacingRetireLeavesNoSubscription(t *testing.T) {
	w := NewWorld()
	started := make(chan struct{})
	release := make(chan struct{})
	var block atomic.Bool
	c := NewCollection(w, "race", func(r row) string { return r.ID }).Renders(func(r row) templ.Component {
		return templ.ComponentFunc(func(_ context.Context, buf io.Writer) error {
			if block.Load() {
				close(started)
				<-release
			}
			_, err := io.WriteString(buf, "<td>"+r.Text+"</td>")
			return err
		})
	}).History(0)
	if err := c.Upsert(row{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	s := newTestSession(t, w, "race-sub")
	block.Store(true)
	done := make(chan error, 1)
	go func() { done <- s.subscribeCollections(map[string]int64{"race": 0}) }()
	<-started
	s.retire()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := w.subscriberCount("race"); n != 0 {
		t.Fatalf("a session retiring during subscribe left %d subscribers", n)
	}
	w.mu.RLock()
	_, tracked := w.sessionSubs[s]
	w.mu.RUnlock()
	if tracked {
		t.Fatal("retired session kept subscription bookkeeping")
	}
}

func TestCollectionForgetRacingSubscribeLeavesNothing(t *testing.T) {
	w := NewWorld()
	started := make(chan struct{})
	release := make(chan struct{})
	var block atomic.Bool
	f := NewCollectionFamily[row](w, "fam", func(r row) string { return r.ID }).
		Renders(func(r row) templ.Component {
			return templ.ComponentFunc(func(_ context.Context, buf io.Writer) error {
				if block.Load() {
					close(started)
					<-release
				}
				_, err := io.WriteString(buf, "<td>"+r.Text+"</td>")
				return err
			})
		}).History(0)
	c, err := f.Get("x")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Upsert(row{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	s := newTestSession(t, w, "forget-sub")
	block.Store(true)
	done := make(chan error, 1)
	go func() { done <- s.subscribeCollections(map[string]int64{c.Topic(): 0}) }()
	<-started
	forgot := make(chan struct{})
	go func() {
		f.Forget("x")
		close(forgot)
	}()
	time.Sleep(time.Millisecond)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-forgot
	w.mu.RLock()
	_, registered := w.collections[c.Topic()]
	w.mu.RUnlock()
	if registered {
		t.Fatal("Forget kept the collection registered")
	}
	if n := w.subscriberCount(c.Topic()); n != 0 {
		t.Fatalf("Forget racing subscribe left %d subscribers", n)
	}
	w.mu.RLock()
	_, tracked := w.sessionSubs[s]
	w.mu.RUnlock()
	if tracked {
		t.Fatal("Forget racing subscribe left session bookkeeping")
	}
}
