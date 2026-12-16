// Command pages serves static templ pages with templatic's bundled assets
// and no live state.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"

	"examples/app-routing/internal/app"
	"examples/app-routing/internal/home"
	"examples/app-routing/internal/page"
)

func main() {
	m, err := templatic.ManifestFor(os.Getenv("TC_MODE"), app.DistDir)
	if err != nil {
		log.Fatalf("pages: %v (run `npm run generate` first)", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(home.Static()))
	mux.Handle("GET /about", templ.Handler(home.About()))
	mux.HandleFunc("POST /theme", page.SetTheme)
	mux.Handle("/", templ.Handler(page.StaticNotFound(), templ.WithStatus(http.StatusNotFound)))
	mux.Handle("GET /static/", app.Static())
	mux.Handle("GET /_templatic/", app.Assets())

	log.Printf("pages: listening on %s", app.Addr())
	// No World: App adds only the manifest layer.
	if err := app.Serve(templatic.App(nil, m, page.Middleware(mux))); err != nil {
		log.Fatal(err)
	}
}
