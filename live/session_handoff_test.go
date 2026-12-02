package live

import (
	"testing"
	"time"
)

func TestTakeoverWaitIsBounded(t *testing.T) {
	old := attachWait
	attachWait = 20 * time.Millisecond
	t.Cleanup(func() { attachWait = old })

	w := NewWorld()
	s := &Session{world: w, sid: "h3"}
	s.attach(newConn(func() {}))
	_, stale, resumed, _ := s.attach(newConn(func() {}))
	if !stale || !resumed {
		t.Fatalf("stale=%v resumed=%v, want a stale resume", stale, resumed)
	}
}
