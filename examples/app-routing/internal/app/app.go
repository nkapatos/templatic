// Package app builds the example app once for every entry point: the
// world, its features and the routes each router mounts.
package app

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"

	"examples/app-routing/internal/chat"
	"examples/app-routing/internal/home"
	"examples/app-routing/internal/items"
	"examples/app-routing/internal/monitor"
	"examples/app-routing/internal/orders"
	"examples/app-routing/internal/page"
	"examples/app-routing/internal/places"
	"examples/app-routing/internal/queue"
	"examples/app-routing/internal/signup"
	"examples/app-routing/internal/ticker"
)

// DistDir is where generate writes the bundle and its manifest.
const DistDir = ".templatic/dist"

// Route is one method and path, in net/http pattern syntax ({id}), and its handler.
type Route struct {
	Method  string
	Path    string
	Handler http.Handler
}

// App is the built app: its world, routes and manifests.
type App struct {
	World     *live.World
	Routes    []Route
	Manifests *templatic.ManifestSource
}

// New builds the world and every feature.
func New() (*App, error) {
	// The chat's logins admit its pages; pages without a user connect
	// anonymously. The login cookie is captured so a logout ends its pages.
	logins := chat.NewLogins()
	opts := []live.Option{live.WithAdmit(logins.Admits), live.WithRequestCookies(chat.Cookie)}
	// Page tokens are HMAC-signed. Set TC_KEY (32+ random bytes) in
	// production; without it a per-process development key is used.
	if key := os.Getenv("TC_KEY"); key != "" {
		opts = append(opts, live.WithKey([]byte(key)))
	}
	// The ticker's load knobs: TICKER_SYMBOLS instruments, TICKER_RATE price
	// changes a second, and TICKER_WINDOW, the coalesce window of the whole world.
	symbols, err := envInt("TICKER_SYMBOLS", 100)
	if err != nil {
		return nil, err
	}
	rate, err := envInt("TICKER_RATE", 50)
	if err != nil {
		return nil, err
	}
	if v := os.Getenv("TICKER_WINDOW"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("TICKER_WINDOW: %w", err)
		}
		opts = append(opts, live.WithCoalesceWindow(d))
	}
	w := live.NewWorld(opts...)

	hm := home.Register(w)
	it := items.Register(w)
	od := orders.Register(w)
	ch := chat.Register(w, logins)
	mo := monitor.Register(w)
	su := signup.Register(w)
	qu := queue.Register(w)
	ti := ticker.Register(w, symbols, rate)

	m, err := templatic.ManifestFor(os.Getenv("TC_MODE"), DistDir)
	if err != nil {
		return nil, fmt.Errorf("%w (run `npm run generate` first)", err)
	}
	m.Notify(w)

	a := &App{
		World:     w,
		Manifests: m,
		Routes: []Route{
			{"GET", "/", hm.Home},
			{"GET", "/help", hm.Help},
			{"POST", "/theme", http.HandlerFunc(page.SetTheme)},
			{"POST", "/_nav/settled", navSettled(w)},
			{"POST", "/tank/fill", hm.Fill},
			{"POST", "/tank/empty", hm.Empty},
			{"POST", "/count/add", hm.Add},
			{"GET", "/orders", od.Table},
			{"GET", orders.FreshPath, od.Table},
			{"GET", "/orders/new", od.New},
			{"GET", "/orders/client", od.Client},
			{"GET", "/orders/{id}/edit", od.Edit},
			{"POST", "/orders", od.Save},
			{"POST", "/orders/{id}", od.Save},
			{"GET", "/login", ch.Login},
			{"POST", "/login", ch.LoginPost},
			{"POST", "/logout", ch.Logout},
			{"GET", "/chat", ch.Index},
			{"GET", "/chat/{room}", ch.Room},
			{"POST", "/chat/{room}/messages", ch.Post},
			{"POST", "/chat/{room}/messages/{id}/like", ch.Like},
			{"POST", "/chat/{room}/messages/{id}/delete", ch.Delete},
			{"POST", "/chat/{room}/notice", ch.Notice},
			{"POST", "/chat/{room}/wave", ch.Wave},
			{"GET", "/live", mo.Page},
			{"POST", "/live/window", mo.Window},
			{"POST", "/live/rate", mo.Rate},
			{"GET", "/signup", su.Page},
			{"POST", "/signup", su.Post},
			{"GET", "/queue", qu.Page},
			{"POST", "/queue/move", qu.Move},
			{"GET", "/map", places.Page},
			{"GET", "/ticker", ti.Page},
			{"GET", "/items", it.List},
			{"GET", "/items/{id}", it.Show},
			{"POST", "/items/{id}/like", it.LikeForm},
		},
	}
	for i, r := range a.Routes {
		if r.Method == http.MethodGet {
			a.Routes[i].Handler = revalidate(r.Handler)
		}
	}
	return a, nil
}

// revalidate marks next's pages as HTML that browsers may keep (bfcache)
// but must revalidate before reuse.
func revalidate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// Handler wraps a router with what every entry point puts in front of it.
// The forms have no CSRF token of their own: cross-origin POSTs are refused
// for the whole app. Responses are gzipped for clients that accept it.
func (a *App) Handler(router http.Handler) http.Handler {
	return gzipHandler(http.NewCrossOriginProtection().Handler(templatic.App(a.World, a.Manifests, page.Middleware(router))))
}

// Static serves public/.
func Static() http.Handler {
	return http.StripPrefix("/static/", http.FileServer(http.Dir("public")))
}

// Assets serves the bundle.
func Assets() http.Handler {
	return http.StripPrefix("/_templatic/", templatic.Assets(DistDir))
}

// envInt reads a positive integer from the environment, or def when unset.
func envInt(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s wants a positive integer, got %q", name, v)
	}
	return n, nil
}

// Addr is the listen address: ADDR, or :8080.
func Addr() string {
	if v := os.Getenv("ADDR"); v != "" {
		return v
	}
	return ":8080"
}
