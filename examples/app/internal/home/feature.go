package home

import (
	"log"
	"net/http"
	"time"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"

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

// Register declares the tank and count on w, starts the drain and returns the handlers.
func Register(w *live.World) *Feature {
	st := &state{
		tank:  live.NewCell(w, "tank.level", 50),
		count: live.NewCell(w, "count", 0),
	}
	st.level = w.Region("count.level", func() templc.Component { return level(st.count.Get()) })
	go drain(st.tank, time.Second)

	home := func(rw http.ResponseWriter, r *http.Request, failed live.FormState, status int) {
		tip := tipIndex(r.URL.Query().Get("tip"))
		templc.Handler(homePage(st, tip, failed), templc.WithStatus(status)).ServeHTTP(rw, r)
	}
	Fill.Handle(w, func(_ *live.Session, in FillIn) (any, error) {
		st.tank.Update(func(v int) int { return min(v+in.Amount, Capacity) })
		return nil, nil
	})
	Empty.Handle(w, func(_ *live.Session, _ struct{}) (any, error) {
		st.tank.Set(0)
		return nil, nil
	})
	Add.Handle(w, func(_ *live.Session, in AddIn) (any, error) {
		st.count.Update(func(v int) int { return v + in.N })
		if err := w.Redraw(st.level.Name()); err != nil {
			log.Printf("home: redraw: %v", err)
		}
		return nil, nil
	})
	return &Feature{
		Home:  http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { home(rw, r, live.FormState{}, http.StatusOK) }),
		Help:  templc.Handler(helpPage()),
		Fill:  Fill.Form(w, nil),
		Empty: Empty.Form(w, nil),
		Add:   Add.Form(w, page.Refused(home)),
	}
}

// drain lowers level by one every interval, down to zero; it never returns.
func drain(level *live.Cell[int], interval time.Duration) {
	for range time.Tick(interval) {
		level.Update(func(v int) int { return max(v-1, 0) })
	}
}
