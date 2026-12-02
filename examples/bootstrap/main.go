// Command bootstrap brings Bootstrap 5 from npm into a templatic app: its
// CSS and JS in the app bundle, tooltips on live markup through a hook, and
// a modal form that closes when its command succeeds.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/ui"

	"examples/bootstrap/components"
)

// distDir is where `templatic generate` writes the bundle and tc.json.
const distDir = ".templatic/dist"

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}

	// Page tokens are HMAC-signed. Set TC_KEY (32+ random bytes) in
	// production; without it a per-process development key is used.
	var opts []live.Option
	if key := os.Getenv("TC_KEY"); key != "" {
		opts = append(opts, live.WithKey([]byte(key)))
	}
	w := live.NewWorld(opts...)
	b := newBoard(w)

	manifests, err := templatic.ManifestFor(os.Getenv("TC_MODE"), distDir)
	if err != nil {
		log.Fatalf("bootstrap: %v (run `go tool templatic generate` first)", err)
	}
	manifests.Notify(w)

	report := func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
		c := components.ReportPage(b.all(), failed)
		templ.Handler(c, templ.WithStatus(status)).ServeHTTP(rw, r)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		templ.Handler(components.Home(b.region, b.all())).ServeHTTP(rw, r)
	})
	// The modal's no-JS path: the report form as a page.
	mux.HandleFunc("GET /report", func(rw http.ResponseWriter, r *http.Request) {
		report(rw, r, nil, http.StatusOK)
	})
	// The status buttons cannot send invalid input, so a refusal is a plain 400.
	mux.Handle("POST /set", components.Set.Form(w,
		func(_ *http.Request, _ *live.Session, in components.SetIn) (live.Next, error) {
			if err := b.set(in); err != nil {
				return nil, err
			}
			return live.Redirect("/"), nil
		}, nil))
	mux.Handle("POST /report", components.Report.Form(w,
		func(_ *http.Request, _ *live.Session, in components.ReportIn) (live.Next, error) {
			if err := b.report(in); err != nil {
				return nil, err
			}
			return live.Redirect("/"), nil
		},
		func(rw http.ResponseWriter, r *http.Request, err error) {
			if len(live.InputErrors(err)) == 0 {
				http.Error(rw, "could not report", live.HTTPStatus(err))
				return
			}
			report(rw, r, ui.Failed(r, err), http.StatusUnprocessableEntity)
		}))
	w.Mount(mux, "/live")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("public"))))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))

	log.Printf("bootstrap: listening on %s", addr)
	// No WriteTimeout: it would cut every live stream.
	srv := &http.Server{
		Addr:              addr,
		Handler:           templatic.App(w, manifests, mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
