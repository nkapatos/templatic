package orders

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"

	"examples/app/internal/page"
)

// FreshPath is the variation of /orders whose table catches up when its
// live channel connects.
const FreshPath = "/orders/fresh"

// TableRegion renders the orders table into a session's table region.
var TableRegion = live.DeclareSessionRegion[Result](TableTopic)

func init() { TableRegion.Renders(Table) }

// onTable reports whether a page at path shows the server table.
func onTable(path string) bool { return path == "/orders" || path == FreshPath }

// Feature holds the handlers the app routes.
type Feature struct {
	Table http.Handler // GET /orders and GET /orders/fresh
	New   http.Handler // GET /orders/new
	Edit  http.Handler // GET /orders/{id}/edit
	Save  http.Handler // POST /orders and POST /orders/{id}
}

// feature wires the store to a world: the summary cells and every
// session's table.
type feature struct {
	w    *live.World
	st   *store
	rows *live.Cell[int]
	last *live.Cell[string]
}

// Register declares the orders on w, starts the changes every 3 seconds
// and returns the handlers.
func Register(w *live.World) *Feature {
	st := newStore(300, time.Now())
	f := &feature{
		w:    w,
		st:   st,
		rows: live.NewCell(w, "orders.rows", st.len()),
		last: live.NewCell(w, "orders.last", "none yet"),
	}
	w.OnConnect(func(s *live.Session) {
		u := s.URL()
		if u.Path == FreshPath {
			if err := TableRegion.Swap(s, st.query(ParseView(u.Query()))); err != nil {
				log.Printf("orders: fresh connect: %v", err)
			}
		}
	})
	go func() {
		for now := range time.Tick(3 * time.Second) {
			f.changed(st.tick(now), now)
		}
	}()

	Save.Handle(w, func(_ *live.Session, in OrderIn) (any, error) {
		now := time.Now()
		o, err := st.save(in, now)
		if err != nil {
			return nil, err
		}
		f.changed([]Order{o}, now)
		return live.Redirect(View{}.Clean().WithOpen(strconv.Itoa(o.ID)).URL()), nil
	})
	edit := func(rw http.ResponseWriter, r *http.Request, state live.FormState, status int) {
		id := r.PathValue("id")
		if id == "" {
			templc.Handler(newPage(state), templc.WithStatus(status)).ServeHTTP(rw, r)
			return
		}
		o, ok := st.get(id)
		if !ok {
			page.ServeNotFound(rw, r, "There is no order "+id+".")
			return
		}
		templc.Handler(editPage(o, state), templc.WithStatus(status)).ServeHTTP(rw, r)
	}
	form := func(rw http.ResponseWriter, r *http.Request) { edit(rw, r, live.FormState{}, http.StatusOK) }
	return &Feature{
		Table: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			templc.Handler(tablePage(f.rows, f.last, st.query(ParseView(r.URL.Query())))).ServeHTTP(rw, r)
		}),
		New:  http.HandlerFunc(form),
		Edit: http.HandlerFunc(form),
		// Success moves to the table with the order open; refused input
		// renders the form again with 422.
		Save: Save.Form(w, page.Refused(edit)),
	}
}

// changed pushes changed orders everywhere they show: the summary cells
// and every table session's own view.
func (f *feature) changed(orders []Order, now time.Time) {
	f.rows.Set(f.st.len())
	f.last.Set(now.Format("15:04:05"))
	err := TableRegion.Refresh(f.w, func(s *live.Session) (Result, bool) {
		u := s.URL()
		if !onTable(u.Path) {
			return Result{}, false
		}
		return f.st.query(ParseView(u.Query())), true
	})
	if err != nil {
		log.Printf("orders: refresh: %v", err)
	}
}
