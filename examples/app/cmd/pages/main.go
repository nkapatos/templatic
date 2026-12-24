// Command pages serves static templ pages with templatic's bundled assets
// and no live state.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/templc"

	"examples/app/internal/app"
	"examples/app/internal/home"
	"examples/app/internal/page"
)

func main() {
	m, err := templatic.ManifestFor(os.Getenv("TC_MODE"), app.DistDir)
	if err != nil {
		log.Fatalf("pages: %v (run `npm run generate` first)", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templc.Handler(home.Static()))
	mux.Handle("GET /about", templc.Handler(home.About()))
	mux.HandleFunc("POST /theme", page.SetTheme)
	mux.Handle("/", templc.Handler(page.StaticNotFound(), templc.WithStatus(http.StatusNotFound)))
	mux.Handle("GET /static/", app.Static())
	mux.Handle("GET /_templatic/", app.Assets())

	log.Printf("pages: listening on %s", app.Addr())
	// No World: App adds only the manifest layer.
	if err := app.Serve(templatic.App(nil, m, page.Middleware(mux))); err != nil {
		log.Fatal(err)
	}
}
