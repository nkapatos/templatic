package live_test

import (
	"testing"

	"github.com/a-h/templ"

	"github.com/nkapatos/templatic/live"
)

func TestCellAttrRendersThroughTheRenderRule(t *testing.T) {
	w := live.NewWorld()
	state := live.NewCell(w, "orb.state", "idle")
	got := state.Attr("data-state")
	want := templ.Attributes{"data-tc-a": "", "data-tc-a-data-state": "orb.state", "data-state": "idle"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %v, want %v (all: %v)", k, got[k], v, got)
		}
	}
	for _, v := range []any{"", nil} {
		a := live.DeclareSessionCell("orb.badge", v).Attr("aria-label", v)
		if _, ok := a["aria-label"]; ok || a["data-tc-a-aria-label"] != "orb.badge" {
			t.Fatalf("%v: %v", v, a)
		}
	}
	if a := live.DeclareSessionCell("n", 0).Attr("value", 3); a["value"] != "3" {
		t.Fatalf("numbers render literally: %v", a)
	}

}

func TestCellAttrAllowlist(t *testing.T) {
	for _, ok := range []string{"data-state", "aria-busy", "class", "value", "Data-State"} {
		live.DeclareSessionCell("t", "").Attr(ok, "x")
	}
	for _, bad := range []string{"href", "src", "style", "onclick", "data-", "aria-", "data-tc-cell", "id", "data-x y", `data-"x`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%q did not panic", bad)
				}
			}()
			live.DeclareSessionCell("t", "").Attr(bad, "x")
		}()
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("bad topic did not panic")
			}
		}()
		live.DeclareSessionCell("bad topic", "").Attr("class", "x")
	}()
}
