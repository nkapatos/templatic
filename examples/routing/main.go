// Command routing is a minimal example of one-way body-swap navigation.
//
// Every page is a normal server-rendered templ page served from the same
// handler path a full navigation uses. The persistent head holds templatic's
// Boot/live runtime plus the page lifecycle and swap modules; the body is
// replaced on opted-in link clicks and the live connection stays open. There
// are no fragment routes or special page handlers.
package main

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"

	"examples/routing/components"
)

// distDir is where `templatic generate` writes the bundle and tc.json.
const distDir = ".templatic/dist"

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}

	var opts []live.Option
	if key := os.Getenv("TC_KEY"); key != "" {
		opts = append(opts, live.WithKey([]byte(key)))
	}
	w := live.NewWorld(opts...)
	homeCell := live.NewCell(w, "routing.home", 0)
	aboutCell := live.NewCell(w, "routing.about", 0)
	go func() {
		for range time.Tick(time.Second) {
			homeCell.Update(func(v int) int { return v + 1 })
			aboutCell.Update(func(v int) int { return v + 1 })
		}
	}()

	manifests, err := templatic.ManifestFor(os.Getenv("TC_MODE"), distDir)
	if err != nil {
		log.Fatalf("routing: %v (run `go tool templatic generate` first)", err)
	}
	manifests.Notify(w)
	defer manifests.Close()

	render := func(rw http.ResponseWriter, r *http.Request, c templ.Component) {
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(c).ServeHTTP(rw, r)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Home(manifests.Current(), r.URL.Path, homeCell))
	})
	mux.HandleFunc("GET /about", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.About(manifests.Current(), r.URL.Path, aboutCell))
	})
	mux.HandleFunc("GET /items/{id}", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Item(manifests.Current(), r.URL.Path, r.PathValue("id")))
	})
	mux.HandleFunc("GET /plain", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Plain(manifests.Current(), r.URL.Path))
	})
	mux.HandleFunc("GET /plain/next", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.PlainNext(manifests.Current(), r.URL.Path))
	})
	components.Bump.Handle(w, func(_ *live.Session, in components.BumpIn) (any, error) {
		if in.By == 0 {
			in.By = 1
		}
		homeCell.Update(func(v int) int { return v + in.By })
		return live.At(fmt.Sprintf("/?step=%d", homeCell.Get())), nil
	})
	mux.Handle("POST /bump", components.Bump.Form(w, nil))

	// The post-swap notification. It is session metadata, not routing
	// authority: the page was already rendered and served by its normal
	// handler. A real app would update its live session here (URL, topics).
	mux.HandleFunc("POST /_nav/settled", func(rw http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			http.Error(rw, "bad body", http.StatusBadRequest)
			return
		}
		var in struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			http.Error(rw, "bad json", http.StatusBadRequest)
			return
		}
		if in.Path == "" || in.Path[0] != '/' || strings.HasPrefix(in.Path, "//") || strings.ContainsAny(in.Path, "\r\n") {
			http.Error(rw, "path must be a same-origin path", http.StatusBadRequest)
			return
		}
		if s := w.SessionFor(r); s != nil {
			s.SetURL(in.Path)
		}
		log.Printf("routing: navigation settled on %s", in.Path)
		rw.WriteHeader(http.StatusNoContent)
	})

	w.Mount(mux, "/live")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("public"))))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))

	log.Printf("routing: listening on %s", addr)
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
