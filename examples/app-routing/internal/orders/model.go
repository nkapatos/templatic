// Package orders is the orders feature: a store the server keeps changing,
// a server-rendered table whose view lives in the URL, forms to add and
// edit an order, and the same orders in a client-side table island.
package orders

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nkapatos/templatic/live"
)

// Order is one order: a row of the server table and of the island.
type Order struct {
	ID       int      `json:"id"`
	Customer string   `json:"customer"`
	Status   string   `json:"status"`
	Amount   int      `json:"amount"` // cents
	Placed   string   `json:"placed"` // YYYY-MM-DD
	Priority bool     `json:"priority"`
	Tags     []string `json:"tags"`
	// Updated is when the order last changed; the island does not use it.
	Updated time.Time `json:"-"`
}

// Key is the order's item key in the orders collection.
func (o Order) Key() string { return "o" + strconv.Itoa(o.ID) }

// Statuses and Tags are the choices an order has, in display order.
var (
	Statuses = []string{"pending", "paid", "shipped", "refunded"}
	Tags     = []string{"gift", "express", "fragile"}
)

// Topics: the collection the island binds, and the table session region.
const (
	CollectionTopic = "orders.all"
	TableTopic      = "orders"
)

// TableProps are the props of the order-table island.
type TableProps struct {
	Orders live.Snapshot[Order] `json:"orders"`
}

// PageSize is how many rows one page of the server table shows.
const PageSize = 20

// Columns are the sortable columns, in display order; the first is the
// default sort, newest first.
var Columns = []struct{ Key, Label string }{
	{"updated", "Updated"},
	{"id", "Order"},
	{"customer", "Customer"},
	{"status", "Status"},
	{"amount", "Amount"},
}

// View is one viewer's place in the table: status tab, search, sort,
// page and the open order. It is Navigate's input and the URL's query.
type View struct {
	Status string `json:"status"`
	Q      string `json:"q"`
	Sort   string `json:"sort"`
	Dir    string `json:"dir"`
	Page   int    `json:"page"`
	Open   string `json:"open"`
}

// Result is a View with what it selects: the table region's view model.
type Result struct {
	View  View
	Rows  []Order
	Total int // rows matching the tab and search
	Pages int
	Fresh time.Time // rows updated at this time changed in the latest tick
	Open  *Order    // the open order, nil when none
}

// Navigate moves a viewer to a View; its handler swaps the table region
// and declares the View's URL.
var Navigate = live.NewCommand[View]("orders.view").Swaps(TableTopic)

// ParseView reads a View from a URL query; unknown or missing values fall
// back to the defaults.
func ParseView(q url.Values) View {
	page, _ := strconv.Atoi(q.Get("page"))
	return View{
		Status: q.Get("status"), Q: q.Get("q"), Sort: q.Get("sort"),
		Dir: q.Get("dir"), Page: page, Open: q.Get("open"),
	}.Clean()
}

// Clean returns v with every field in range. The page's upper bound and
// whether Open exists depend on the data; the query applies them.
func (v View) Clean() View {
	if !slices.Contains(Statuses, v.Status) {
		v.Status = ""
	}
	v.Q = strings.TrimSpace(v.Q)
	if len(v.Q) > 64 {
		v.Q = strings.ToValidUTF8(v.Q[:64], "")
	}
	if !slices.ContainsFunc(Columns, func(c struct{ Key, Label string }) bool { return c.Key == v.Sort }) {
		v.Sort = Columns[0].Key
	}
	if v.Dir != "asc" && v.Dir != "desc" {
		v.Dir = defaultDir(v.Sort)
	}
	v.Page = max(v.Page, 1)
	return v
}

// URL returns the page address of v, leaving out fields at their default.
func (v View) URL() string {
	q := url.Values{}
	if v.Status != "" {
		q.Set("status", v.Status)
	}
	if v.Q != "" {
		q.Set("q", v.Q)
	}
	if v.Sort != Columns[0].Key {
		q.Set("sort", v.Sort)
	}
	if v.Dir != defaultDir(v.Sort) {
		q.Set("dir", v.Dir)
	}
	if v.Page > 1 {
		q.Set("page", strconv.Itoa(v.Page))
	}
	if v.Open != "" {
		q.Set("open", v.Open)
	}
	if len(q) == 0 {
		return "/orders"
	}
	return "/orders?" + q.Encode()
}

// WithStatus returns v on a status tab from the first page, keeping the
// search and sort.
func (v View) WithStatus(s string) View { v.Status, v.Page, v.Open = s, 1, ""; return v }

// SortedBy returns v sorted by col from the first page: the column's
// default direction, or the other one when v is already sorted by col.
func (v View) SortedBy(col string) View {
	dir := defaultDir(col)
	if v.Sort == col {
		dir = map[string]string{"asc": "desc", "desc": "asc"}[v.Dir]
	}
	v.Sort, v.Dir, v.Page = col, dir, 1
	return v
}

// OnPage returns v at page n.
func (v View) OnPage(n int) View { v.Page = n; return v }

// WithOpen returns v with order id open; "" closes it.
func (v View) WithOpen(id string) View { v.Open = id; return v }

// Newest first is the useful order for the update time; every other column
// starts ascending.
func defaultDir(col string) string {
	if col == "updated" {
		return "desc"
	}
	return "asc"
}

// OrderIn is Save's input: the form's fields, decoded the same way with the runtime or a native POST.
type OrderIn struct {
	// ID is empty for a new order; the {id} route wildcard fills it.
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Amount   int    `json:"amount"` // whole dollars
	Status   string `json:"status"`
	// An unchecked box sends nothing, so the field stays false.
	Priority bool `json:"priority"`
	// One value per checked box.
	Tags []string `json:"tags"`
}

// Validate reports every refused field at once; the priority rule names
// no field, so it shows in the form's ui.FormError slot.
func (in OrderIn) Validate() error {
	var errs []error
	switch c := strings.TrimSpace(in.Customer); {
	case c == "":
		errs = append(errs, live.Invalid("customer", "enter a customer"))
	case utf8.RuneCountInString(c) > 40:
		errs = append(errs, live.Invalid("customer", "keep it under 40 characters"))
	}
	if in.Amount < 1 || in.Amount > 10000 {
		errs = append(errs, live.Invalid("amount", "between 1 and 10000"))
	}
	if !slices.Contains(Statuses, in.Status) {
		errs = append(errs, live.Invalid("status", "pick a status"))
	}
	for _, t := range in.Tags {
		if !slices.Contains(Tags, t) {
			errs = append(errs, live.Invalid("tags", "unknown tag "+t))
			break
		}
	}
	if in.Priority && in.Status == "refunded" {
		errs = append(errs, live.Invalid("", "a refunded order cannot be priority"))
	}
	return errors.Join(errs...)
}

// Save creates an order (empty ID) or updates the order with ID.
var Save = live.NewCommand[OrderIn]("orders.save")

func money(cents int) string { return fmt.Sprintf("$%d.%02d", cents/100, cents%100) }

func ariaSort(v View, col string) string {
	switch {
	case v.Sort != col:
		return "none"
	case v.Dir == "asc":
		return "ascending"
	default:
		return "descending"
	}
}
