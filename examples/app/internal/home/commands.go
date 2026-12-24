// Package home is the home page: a shared tank the server drains (live
// cells), a count with a live region and a validated form, and an
// enhanced tip link. It also holds the pages served without live state.
package home

import (
	"fmt"

	"github.com/nkapatos/templatic/live"
)

// Capacity is the most the tank holds.
const Capacity = 100

// FillIn is the input of Fill: how much one press adds.
type FillIn struct {
	Amount int `json:"amount"`
}

// Validate refuses an amount outside 1..Capacity.
func (in FillIn) Validate() error {
	if in.Amount < 1 || in.Amount > Capacity {
		return live.Invalid("amount", fmt.Sprintf("fill between 1 and %d", Capacity))
	}
	return nil
}

// Fill adds Amount to the tank, up to Capacity.
var Fill = live.NewCommand[FillIn]("tank.fill")

// Empty sets the tank to zero.
var Empty = live.NewCommand[struct{}]("tank.empty")

// AddIn is the input of Add and of its form.
type AddIn struct {
	N int `json:"n"`
}

// MaxStep is the largest step Add takes either way.
const MaxStep = 100

// Validate refuses steps outside -MaxStep..MaxStep.
func (in AddIn) Validate() error {
	if in.N < -MaxStep || in.N > MaxStep {
		return live.Invalid("n", fmt.Sprintf("pick a step between %d and %d", -MaxStep, MaxStep))
	}
	return nil
}

// Add adds N to the count.
var Add = live.NewCommand[AddIn]("count.add")

// Goal is the count at which the level badge turns green.
const Goal = 10

// Tip is one card of the tips region.
type Tip struct {
	Title, Body string
}

var tips = []Tip{
	{"Escape closes", "Open the More menu, then press Escape: it closes and focus returns to its button."},
	{"Click outside", "An open menu closes when you click anywhere else on the page."},
	{"Swapped in", "This card came from the server. Its menu works even though it first appeared after navigation."},
}

// tipIndex parses a ?tip= value, falling back to the first tip.
func tipIndex(s string) int {
	var n int
	if _, err := fmt.Sscan(s, &n); err != nil || n < 0 || n >= len(tips) {
		return 0
	}
	return n
}

// tipURL is the page address for tip n.
func tipURL(n int) string { return fmt.Sprintf("/?tip=%d", n) }

func next(n int) int { return (n + 1) % len(tips) }
