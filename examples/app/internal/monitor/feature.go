package monitor

import (
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"slices"
	"time"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"
)

// Feature holds the handlers the app routes.
type Feature struct {
	Page   http.Handler // GET /live
	Window http.Handler // POST /live/window
	Rate   http.Handler // POST /live/rate
}

// feature is the world state the page shows.
type feature struct {
	series *live.Cell[[]int]
	window *live.Cell[int]
	rows   *live.Collection[Row]
	rate   *live.Cell[int]
	next   int // the last row id; only add's callers touch it, one at a time
}

// Register declares the chart cells and the log on w, fills the log,
// starts the traffic sampler and the log writer, and returns the handlers.
func Register(w *live.World) *Feature {
	f := &feature{
		series: live.NewCell(w, "traffic.series", []int{}),
		window: live.NewCell(w, "traffic.window", 30),
		// No Tail: a new row goes on top; past LogSize the oldest drops, on
		// the server and on every page.
		rows: live.NewCollection(w, LogTopic, Row.Key).Limit(LogSize),
		rate: live.NewCell(w, "log.rate", 1),
	}
	f.add(LogSize)
	go f.sample(time.Second)
	go f.write()

	SetWindow.Handle(w, func(_ *live.Session, in WindowIn) (any, error) {
		f.window.Set(in.Points)
		return nil, nil
	})
	SetRate.Handle(w, func(_ *live.Session, in RateIn) (any, error) {
		f.rate.Set(in.PerSecond)
		return nil, nil
	})
	return &Feature{
		Page: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			chart := ChartProps{Series: f.series.Get(), Window: f.window.Get()}
			templc.Handler(livePage(chart, LogProps{Rows: f.rows.Snapshot()}, f.rate)).ServeHTTP(rw, r)
		}),
		Window: SetWindow.Form(w, nil),
		Rate:   SetRate.Form(w, nil),
	}
}

// sample appends a made-up requests/sec reading every interval, keeping the
// last MaxPoints; it never returns.
func (f *feature) sample(interval time.Duration) {
	rps := 120
	for range time.Tick(interval) {
		rps = max(0, rps+rand.IntN(41)-20)
		f.series.Update(func(old []int) []int {
			// A new slice: the old one may still be read by a render.
			return slices.Concat(old[max(0, len(old)-MaxPoints+1):], []int{rps})
		})
	}
}

// write adds one row at a time at the rate the rate cell says; it never returns.
func (f *feature) write() {
	for {
		if n := f.rate.Get(); n > 0 {
			time.Sleep(time.Second / time.Duration(n))
			f.add(1)
		} else {
			time.Sleep(200 * time.Millisecond)
		}
	}
}

var (
	levels = []string{"info", "info", "info", "warn", "error"}
	verbs  = []string{"GET", "POST", "PUT", "DELETE"}
	paths  = []string{"/orders", "/orders/{id}", "/chat", "/items", "/live", "/signup"}
)

// add puts n made-up rows on top of the log, in one change.
func (f *feature) add(n int) {
	fresh := make([]Row, n)
	now := time.Now()
	for i := range fresh {
		f.next++
		fresh[i] = Row{
			ID:    f.next,
			At:    now.Format("15:04:05.000"),
			Level: levels[rand.IntN(len(levels))],
			Text:  fmt.Sprintf("%s %s %d in %dms", verbs[rand.IntN(len(verbs))], paths[rand.IntN(len(paths))], 200+rand.IntN(4)*100, 1+rand.IntN(400)),
		}
	}
	if err := f.rows.Upsert(fresh...); err != nil {
		log.Printf("monitor: log: %v", err)
	}
}
