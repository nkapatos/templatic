package home

import (
	"log"
	"net/http"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/ui"

	"examples/app/internal/page"
)

// state is the home page's shared live state.
type state struct {
	tank  *live.Cell[int]
	count *live.Cell[int]
	level *live.Region
}

// Feature holds the handlers the app routes.
type Feature struct {
	Home  http.Handler // GET /
	Help  http.Handler // GET /help
	Fill  http.Handler // POST /tank/fill
	Empty http.Handler // POST /tank/empty
	Add   http.Handler // POST /count/add
}

// Register declares the tank, the count and the tip command on w, starts
// the tank's drain and returns the handlers.
func Register(w *live.World) *Feature {
	st := &state{
		tank:  live.NewCell(w, "tank.level", 50),
		count: live.NewCell(w, "count", 0),
	}
	st.level = w.Region("count.level", func() templ.Component { return level(st.count.Get()) })
	go drain(st.tank, time.Second)

	// The next tip is swapped into this page's card, and the URL follows it.
	ShowTip.Handle(w, func(s *live.Session, in TipIn) (any, error) {
		if err := TipCardRegion.Swap(s, in.N); err != nil {
			return nil, err
		}
		return live.At(tipURL(in.N)), nil
	})

	home := func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
		tip := tipIndex(r.URL.Query().Get("tip"))
		templ.Handler(homePage(st, tip, failed), templ.WithStatus(status)).ServeHTTP(rw, r)
	}
	return &Feature{
		Home: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { home(rw, r, nil, http.StatusOK) }),
		Help: templ.Handler(helpPage()),
		Fill: Fill.Form(w, func(_ *http.Request, _ *live.Session, in FillIn) (live.Next, error) {
			st.tank.Update(func(v int) int { return min(v+in.Amount, Capacity) })
			return nil, nil
		}, nil),
		Empty: Empty.Form(w, func(_ *http.Request, _ *live.Session, _ struct{}) (live.Next, error) {
			st.tank.Set(0)
			return nil, nil
		}, nil),
		Add: Add.Form(w,
			func(_ *http.Request, _ *live.Session, in AddIn) (live.Next, error) {
				st.count.Update(func(v int) int { return v + in.N })
				if err := w.Redraw(st.level.Name()); err != nil {
					log.Printf("home: redraw: %v", err)
				}
				return live.Redirect("/"), nil
			},
			page.Refused(home)),
	}
}

// drain lowers level by one every interval, down to zero; it never returns.
func drain(level *live.Cell[int], interval time.Duration) {
	for range time.Tick(interval) {
		level.Update(func(v int) int { return max(v-1, 0) })
	}
}
