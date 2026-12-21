package orders

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"
	"github.com/nkapatos/templatic/ui"

	"examples/app/internal/page"
)

// FreshPath is the variation of /orders whose table catches up when its
// live channel connects.
const FreshPath = "/orders/fresh"

// TableRegion renders the orders table into a session's table region.
var TableRegion = live.DeclareSessionRegion[Result](TableTopic)

func init() { TableRegion.Renders(Table) }

// viewOf is the View each session's table last showed.
var viewOf = live.DeclareSessionValue("orders.view", func() View { return View{}.Clean() })

// onTable reports whether a page at path shows the server table.
func onTable(path string) bool { return path == "/orders" || path == FreshPath }

// Feature holds the handlers the app routes.
type Feature struct {
	Table  http.Handler // GET /orders and GET /orders/fresh
	New    http.Handler // GET /orders/new
	Edit   http.Handler // GET /orders/{id}/edit
	Save   http.Handler // POST /orders and POST /orders/{id}
	Client http.Handler // GET /orders/client
}

// feature wires the store to a world: the collection, the summary cells
// and every session's table.
type feature struct {
	w    *live.World
	st   *store
	all  *live.Collection[Order]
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
		all:  live.NewCollection(w, CollectionTopic, Order.Key).Tail(),
		rows: live.NewCell(w, "orders.rows", st.len()),
		last: live.NewCell(w, "orders.last", "none yet"),
	}
	if err := f.all.Reset(st.all()); err != nil {
		panic(err)
	}
	// A session on the table starts at the view its page was loaded with;
	// on FreshPath its table also catches up with changes made since.
	w.OnConnect(func(s *live.Session) {
		u := s.URL()
		if !onTable(u.Path) {
			return
		}
		res := st.query(ParseView(u.Query()))
		viewOf.Set(s, res.View)
		if u.Path != FreshPath {
			return
		}
		if err := TableRegion.Swap(s, res); err != nil {
			log.Printf("orders: fresh connect: %v", err)
		}
	})
	Navigate.Handle(w, f.navigate)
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
	edit := func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
		id := r.PathValue("id")
		if id == "" {
			templc.Handler(newPage(failed), templc.WithStatus(status)).ServeHTTP(rw, r)
			return
		}
		o, ok := st.get(id)
		if !ok {
			page.ServeNotFound(rw, r, "There is no order "+id+".")
			return
		}
		templc.Handler(editPage(o, failed), templc.WithStatus(status)).ServeHTTP(rw, r)
	}
	form := func(rw http.ResponseWriter, r *http.Request) { edit(rw, r, nil, http.StatusOK) }
	return &Feature{
		Table: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			templc.Handler(tablePage(f.rows, f.last, st.query(ParseView(r.URL.Query())))).ServeHTTP(rw, r)
		}),
		New:  http.HandlerFunc(form),
		Edit: http.HandlerFunc(form),
		// Success moves to the table with the order open; refused input
		// renders the form again with 422.
		Save: Save.Form(w, page.Refused(edit)),
		Client: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			templc.Handler(clientPage(TableProps{Orders: f.all.Snapshot()})).ServeHTTP(rw, r)
		}),
	}
}

// navigate swaps the table for this session only, remembers the view for
// later refreshes and declares the URL the session is now at.
func (f *feature) navigate(s *live.Session, in View) (any, error) {
	res := f.st.query(in.Clean())
	viewOf.Set(s, res.View)
	if err := TableRegion.Swap(s, res); err != nil {
		return nil, err
	}
	return live.At(res.View.URL()), nil
}

// changed pushes changed orders everywhere they show: the island's
// collection, the summary cells and every table session's own view.
func (f *feature) changed(orders []Order, now time.Time) {
	if err := f.all.Upsert(orders...); err != nil {
		log.Printf("orders: collection: %v", err)
	}
	f.rows.Set(f.st.len())
	f.last.Set(now.Format("15:04:05"))
	err := TableRegion.Refresh(f.w, func(s *live.Session) (Result, bool) {
		if !onTable(s.URL().Path) {
			return Result{}, false
		}
		return f.st.query(viewOf.Get(s)), true
	})
	if err != nil {
		log.Printf("orders: refresh: %v", err)
	}
}
