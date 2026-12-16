// Command chi serves the app on chi.
package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"examples/app-routing/internal/app"
)

func main() {
	a, err := app.New()
	if err != nil {
		log.Fatalf("app: %v", err)
	}
	log.Printf("app (chi): listening on %s", app.Addr())
	if err := app.Serve(a.Handler(routes(a))); err != nil {
		log.Fatal(err)
	}
}

func routes(a *app.App) http.Handler {
	r := chi.NewRouter()
	for _, rt := range a.Routes {
		r.Method(rt.Method, rt.Path, rt.Handler)
	}
	// World.Mount takes a *http.ServeMux, so the world's two handlers are
	// mounted one by one, at the paths Boot's Live base names.
	r.Method("GET", "/live/stream", a.World.SSE())
	r.Method("POST", "/live/commands", a.World.Commands())
	r.Method("GET", "/static/*", app.Static())
	r.Method("GET", "/_templatic/*", app.Assets())
	return r
}
