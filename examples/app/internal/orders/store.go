package orders

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nkapatos/templatic/live"
)

var customers = []string{"Acme", "Globex", "Initech", "Umbrella", "Hooli", "Stark", "Wayne", "Wonka", "Tyrell", "Cyberdyne", "Soylent", "Vandelay"}

// store holds the orders in id order; it is safe for concurrent use.
type store struct {
	mu    sync.Mutex
	rng   *rand.Rand
	rows  []Order
	fresh time.Time // the time of the latest tick
}

// newStore returns n generated orders, the same for every run.
func newStore(n int, now time.Time) *store {
	st := &store{rng: rand.New(rand.NewPCG(6, 6))}
	for range n {
		st.generate(now.Add(-time.Duration(st.rng.IntN(72*3600)) * time.Second))
	}
	return st
}

// generate appends a made-up order updated at; mu is held or not yet shared.
func (st *store) generate(at time.Time) Order {
	o := Order{
		ID:       1000 + len(st.rows),
		Customer: fmt.Sprintf("%s %d", customers[st.rng.IntN(len(customers))], 1+st.rng.IntN(9)),
		Status:   Statuses[st.rng.IntN(len(Statuses))],
		Amount:   500 + st.rng.IntN(250000),
		Placed:   at.Format(time.DateOnly),
		Updated:  at,
	}
	st.rows = append(st.rows, o)
	return o
}

// tick changes a few orders and sometimes adds one, all stamped now, and
// returns the changed orders.
func (st *store) tick(now time.Time) []Order {
	st.mu.Lock()
	defer st.mu.Unlock()
	now = now.Truncate(time.Second)
	var changed []Order
	for range 1 + st.rng.IntN(3) {
		o := &st.rows[st.rng.IntN(len(st.rows))]
		o.Status = Statuses[st.rng.IntN(len(Statuses))]
		if o.Status == "refunded" {
			o.Priority = false
		}
		o.Amount = max(100, o.Amount+st.rng.IntN(5000)-2500)
		o.Updated = now
		changed = append(changed, *o)
	}
	if st.rng.IntN(2) == 0 {
		changed = append(changed, st.generate(now))
	}
	st.fresh = now
	return changed
}

// all returns every order in id order.
func (st *store) all() []Order {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.rows)
}

// len returns how many orders there are.
func (st *store) len() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.rows)
}

// get returns the order with id.
func (st *store) get(id string) (Order, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if i := st.index(id); i >= 0 {
		return st.rows[i], true
	}
	return Order{}, false
}

// index is the position of the order with id, or -1; mu is held.
func (st *store) index(id string) int {
	n, err := strconv.Atoi(id)
	if err != nil {
		return -1
	}
	return slices.IndexFunc(st.rows, func(o Order) bool { return o.ID == n })
}

// save stores in as a new order, or over the order with in.ID; an unknown
// ID is a 404 on both transports.
func (st *store) save(in OrderIn, now time.Time) (Order, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	o := Order{Placed: now.Format(time.DateOnly)}
	i := -1
	if in.ID != "" {
		if i = st.index(in.ID); i < 0 {
			return Order{}, live.NotFound("no order " + in.ID)
		}
		o = st.rows[i]
	} else {
		o.ID = 1000 + len(st.rows)
	}
	o.Customer = strings.TrimSpace(in.Customer)
	o.Amount = in.Amount * 100
	o.Status = in.Status
	o.Priority = in.Priority
	o.Tags = slices.Clone(in.Tags)
	o.Updated = now
	if i < 0 {
		st.rows = append(st.rows, o)
	} else {
		st.rows[i] = o
	}
	return o, nil
}

// query returns the page of orders v selects, with v's page clamped to the
// pages there are and Open cleared when it names no order.
func (st *store) query(v View) Result {
	st.mu.Lock()
	var rows []Order
	q := strings.ToLower(v.Q)
	for _, o := range st.rows {
		if v.Status != "" && o.Status != v.Status {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(o.Customer), q) || strings.Contains(strconv.Itoa(o.ID), q) {
			rows = append(rows, o)
		}
	}
	var open *Order
	if i := st.index(v.Open); i >= 0 {
		o := st.rows[i]
		open = &o
	} else {
		v.Open = ""
	}
	fresh := st.fresh
	st.mu.Unlock()

	slices.SortStableFunc(rows, func(a, b Order) int {
		c := compare(v.Sort, a, b)
		if c == 0 {
			c = cmp.Compare(a.ID, b.ID)
		}
		if v.Dir == "desc" {
			return -c
		}
		return c
	})
	pages := max(1, (len(rows)+PageSize-1)/PageSize)
	v.Page = min(v.Page, pages)
	lo := (v.Page - 1) * PageSize
	hi := min(lo+PageSize, len(rows))
	return Result{View: v, Rows: rows[lo:hi], Total: len(rows), Pages: pages, Fresh: fresh, Open: open}
}

func compare(col string, a, b Order) int {
	switch col {
	case "id":
		return cmp.Compare(a.ID, b.ID)
	case "customer":
		return strings.Compare(a.Customer, b.Customer)
	case "status":
		return strings.Compare(a.Status, b.Status)
	case "amount":
		return cmp.Compare(a.Amount, b.Amount)
	default:
		return a.Updated.Compare(b.Updated)
	}
}
