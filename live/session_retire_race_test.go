package live

import "testing"

func TestAttachRefusesARetiredSession(t *testing.T) {
	w := NewWorld()
	s := &Session{world: w, sid: "r1"}
	w.mu.Lock()
	w.sessions["r1"] = s
	w.mu.Unlock()
	s.retire()

	c := newConn(func() {})
	if _, _, _, retired := s.attach(c); !retired {
		t.Fatal("attach to a retired session must report it")
	}
	if s.Attached() {
		t.Fatal("attach to a retired session must not attach")
	}
}
