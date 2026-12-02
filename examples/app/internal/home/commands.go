// Package home is the home page: a shared tank the server drains (live
// cells), a count with a region and a validated form, and client hooks
// with a swapped tip card. It also holds the pages served with no live
// state.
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

// AddIn is the input of Add and of its no-JS form POST.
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
	{"Swapped in", "This card came from the server. Its menu is a new element, and the menu hook mounted on it."},
}

// TipIn is the input of ShowTip: the index of the tip to show.
type TipIn struct {
	N int `json:"n"`
}

// Validate refuses an index with no tip.
func (in TipIn) Validate() error {
	if in.N < 0 || in.N >= len(tips) {
		return live.Invalid("n", fmt.Sprintf("pick a tip between 0 and %d", len(tips)-1))
	}
	return nil
}

// tipTopic is the topic of the tip card session region (TipCardRegion).
const tipTopic = "tip"

// ShowTip swaps the tip card to another tip, for this page only.
var ShowTip = live.NewCommand[TipIn]("tip.show").Swaps(tipTopic)

// tipIndex parses a ?tip= value, falling back to the first tip.
func tipIndex(s string) int {
	var n int
	if _, err := fmt.Sscan(s, &n); err != nil || (TipIn{n}).Validate() != nil {
		return 0
	}
	return n
}

// tipURL is the page that shows tip n, the no-JS target of ShowTip.
func tipURL(n int) string { return fmt.Sprintf("/?tip=%d", n) }

func next(n int) int { return (n + 1) % len(tips) }

// DialogArgs are the dialog hook's arguments; client/dialog.ts declares
// the same shape by hand.
type DialogArgs struct {
	ID string `json:"id"` // the id of the <dialog> the hooked link opens
}
