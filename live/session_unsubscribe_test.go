package live

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
)

func textComponent(s string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	})
}

func TestUnsubscribeStopsCellRegionAndCollection(t *testing.T) {
	w := NewWorld(WithCoalesceWindow(time.Millisecond))
	goneCell := NewCell(w, "gone.cell", 0)
	stay := NewCell(w, "stay.cell", 0)
	w.Region("gone.region", func() templ.Component { return textComponent("r") })
	c := rows(w, "gone.list")
	ts := serveWorld(t, w)
	st := openStreamQuery(t, ts, "unsub", "c=gone.cell,gone.region,gone.list:0,stay.cell", nil)
	readUntilReady(t, st)

	body := `{"sid":"unsub","unsubscribe":["gone.cell","gone.region","gone.list"]}`
	resp, err := http.Post(ts.URL+"/live/commands", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unsubscribe status %d", resp.StatusCode)
	}
	s := sessionOf(w, "unsub")
	if s.uses("gone.cell") {
		t.Fatal("unsubscribed cell is still marked used")
	}
	if n := w.subscriberCount("gone.list"); n != 0 {
		t.Fatalf("unsubscribed collection still has %d subscribers", n)
	}

	goneCell.Set(1)
	_ = w.Redraw("gone.region")
	_ = c.Upsert(row{ID: "a"})
	stay.Set(2)
	deadline := time.Now().Add(2 * time.Second)
	for {
		f, ok := st.next(t, time.Until(deadline))
		if !ok {
			t.Fatal("update of a still-subscribed topic never arrived")
		}
		if strings.Contains(f, `"kind":"resync"`) {
			t.Fatalf("stream ended: %q", f)
		}
		for _, topic := range []string{"gone.cell", "gone.region", "gone.list"} {
			if strings.Contains(f, `"topic":"`+topic+`"`) {
				t.Fatalf("unsubscribed topic %s still arrived: %q", topic, f)
			}
		}
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"stay.cell"`) {
			if !strings.Contains(f, `"v":2`) {
				t.Fatalf("stay cell frame = %q, want value 2", f)
			}
			return
		}
	}
}

func TestReconnectPrunesRemovedTopics(t *testing.T) {
	w := NewWorld(WithResumeGrace(time.Second), WithCoalesceWindow(time.Millisecond))
	goneCell := NewCell(w, "gone.cell", 0)
	stay := NewCell(w, "stay.cell", 0)
	c := rows(w, "gone.list")
	ts := serveWorld(t, w)
	first := openStreamQuery(t, ts, "prune", "c=gone.cell,gone.list:0", nil)
	readUntilReady(t, first)
	first.Close()
	waitFor(t, "session detach", func() bool {
		s := sessionOf(w, "prune")
		return s != nil && !s.Attached()
	})

	second := openStreamQuery(t, ts, "prune", "c=stay.cell", nil)
	readUntilReady(t, second)
	s := sessionOf(w, "prune")
	if s == nil {
		t.Fatal("session vanished during resume")
	}
	if s.uses("gone.cell") || !s.uses("stay.cell") {
		t.Fatalf("reconnect used topics: gone=%v stay=%v", s.uses("gone.cell"), s.uses("stay.cell"))
	}
	if n := w.subscriberCount("gone.list"); n != 0 {
		t.Fatalf("reconnect kept %d subscribers for a removed collection", n)
	}

	goneCell.Set(1)
	_ = c.Upsert(row{ID: "a"})
	stay.Set(2)
	deadline := time.Now().Add(2 * time.Second)
	for {
		f, ok := second.next(t, time.Until(deadline))
		if !ok {
			t.Fatal("update of a still-used topic never arrived after reconnect")
		}
		if strings.Contains(f, `"kind":"resync"`) {
			t.Fatalf("stream ended: %q", f)
		}
		for _, topic := range []string{"gone.cell", "gone.list"} {
			if strings.Contains(f, `"topic":"`+topic+`"`) {
				t.Fatalf("topic %s removed while detached still arrived: %q", topic, f)
			}
		}
		if strings.Contains(f, `"kind":"cell"`) && strings.Contains(f, `"topic":"stay.cell"`) {
			if !strings.Contains(f, `"v":2`) {
				t.Fatalf("stay cell frame = %q, want value 2", f)
			}
			return
		}
	}
}
