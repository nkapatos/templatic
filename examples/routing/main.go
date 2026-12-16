// Command routing is a minimal example of one-way body-swap navigation.
//
// Every page is a normal server-rendered templ page served from the same
// handler path a full navigation uses. The client modules in the head swap
// the body on an opted-in link click, run generated page-module hooks, update
// history, and send a small settled command back to the server. There are no
// fragment routes or special page handlers.
package main

import (
	"encoding/json/v2"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"

	"examples/routing/components"
)

// distDir is where `templatic generate` writes the bundle and tc.json.
const distDir = ".templatic/dist"

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}

	mode := os.Getenv("TC_MODE")
	manifests, err := templatic.ManifestFor(mode, distDir)
	if err != nil {
		log.Fatalf("routing: %v (run `go tool templatic generate` first)", err)
	}
	defer manifests.Close()
	// Re-read the manifest per request in dev so a client rebuild is picked
	// up without restarting the example server.
	current := func() *templatic.Manifest {
		if mode == "dev" {
			if m, err := templatic.LoadManifest(distDir); err == nil {
				return m
			}
		}
		return manifests.Current()
	}

	render := func(rw http.ResponseWriter, r *http.Request, c templ.Component) {
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(c).ServeHTTP(rw, r)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Home(current(), r.URL.Path))
	})
	mux.HandleFunc("GET /about", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.About(current(), r.URL.Path))
	})
	mux.HandleFunc("GET /items/{id}", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Item(current(), r.URL.Path, r.PathValue("id")))
	})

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
		log.Printf("routing: navigation settled on %s", in.Path)
		rw.WriteHeader(http.StatusNoContent)
	})

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("public"))))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))

	log.Printf("routing: listening on %s", addr)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
