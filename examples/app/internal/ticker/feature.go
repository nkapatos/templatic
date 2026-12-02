// Package ticker is the /ticker page: a board of many live prices, changed
// many times a second, on every open page. cmd/load measures it.
package ticker

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic/live"
)

// AsOfTopic is the topic of the time of the last batch; cmd/load times its frames.
const AsOfTopic = "ticker.asof"

// Feature holds the handlers the app routes.
type Feature struct {
	Page http.Handler // GET /ticker
}

// board is the page's live state: a price and a direction per symbol, and
// the time of the last batch.
type board struct {
	symbols []string
	price   *live.CellFamily[string]
	dir     *live.CellFamily[string]
	asOf    *live.Cell[string]
}

// Register declares symbols instruments on w, starts a feed that moves rate
// prices a second, and returns the handlers.
func Register(w *live.World, symbols, rate int) *Feature {
	b := &board{
		price: live.NewCellFamily(w, "ticker.px", ""),
		dir:   live.NewCellFamily(w, "ticker.dir", ""),
		asOf:  live.NewCell(w, AsOfTopic, ""),
	}
	for i := range symbols {
		// Keys go into topics, so they must match [A-Za-z0-9_.-]+.
		sym := fmt.Sprintf("T%03d", i+1)
		b.symbols = append(b.symbols, sym)
		b.price.Get(sym).Set(formatCents(startCents(i)))
	}
	go b.feed(rate, 100*time.Millisecond)
	return &Feature{Page: templ.Handler(tickerPage(b))}
}

// feed moves rate prices a second, in batches every interval, and stamps
// asOf after each batch; it never returns.
func (b *board) feed(rate int, interval time.Duration) {
	cents := make(map[string]int64, len(b.symbols))
	for i, sym := range b.symbols {
		cents[sym] = startCents(i)
	}
	perBatch := float64(rate) * interval.Seconds()
	owed := 0.0
	for range time.Tick(interval) {
		owed += perBatch
		for ; owed >= 1; owed-- {
			sym := b.symbols[rand.IntN(len(b.symbols))]
			step := rand.Int64N(41) - 20
			if step == 0 {
				continue
			}
			cents[sym] = max(cents[sym]+step, 1)
			b.price.Get(sym).Set(formatCents(cents[sym]))
			// Publish the direction only when it flips: an unchanged value
			// would still be a frame to every viewer.
			dir := b.dir.Get(sym)
			if next := direction(step); dir.Get() != next {
				dir.Set(next)
			}
		}
		b.asOf.Set(time.Now().UTC().Format(time.RFC3339Nano))
	}
}

func direction(step int64) string {
	if step > 0 {
		return "up"
	}
	return "down"
}

// startCents is the opening price of the i-th symbol.
func startCents(i int) int64 { return 10_000 + 100*int64(i) }

func formatCents(c int64) string { return fmt.Sprintf("%d.%02d", c/100, c%100) }
