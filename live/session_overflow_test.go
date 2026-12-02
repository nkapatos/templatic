package live

import (
	"testing"
)

func TestValidateTopicRejectsEmpty(t *testing.T) {
	// An empty topic must panic: the coalescer treats "" as a kind-level event.
	for _, bad := range []string{""} {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic on empty topic")
			}
		}()
		validateTopic(bad)
	}
}

func TestNewCellRejectsEmptyTopic(t *testing.T) {
	w := NewWorld()
	defer func() {
		if recover() == nil {
			t.Fatal("expected NewCell to reject an empty topic")
		}
	}()
	NewCell(w, "", int64(0))
}

func TestCoalescerKeepsHighestVersion(t *testing.T) {
	mk := func(version uint64, body string) event {
		return event{kind: KindCell, topic: "tick", version: version, body: []byte(body)}
	}
	out := coalescer{}
	out.add(mk(2, `{"v":"newest"}`))
	out.add(mk(1, `{"v":"stale"}`))
	out.add(mk(3, `{"v":"final"}`))

	events := out.events()
	if len(events) != 1 {
		t.Fatalf("one coalesced cell event expected, got %d", len(events))
	}
	if string(events[0].body) != `{"v":"final"}` {
		t.Fatalf("highest version must win, got %q", events[0].body)
	}

	fresh := coalescer{}
	fresh.add(mk(5, `{"v":"only"}`))
	if got := fresh.events(); len(got) != 1 || string(got[0].body) != `{"v":"only"}` {
		t.Fatalf("single offer must stay: %+v", got)
	}
}
