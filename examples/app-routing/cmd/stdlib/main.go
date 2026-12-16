// Command stdlib serves the app on net/http's ServeMux.
package main

import (
	"log"
	"net/http"

	"examples/app-routing/internal/app"
)

func main() {
	a, err := app.New()
	if err != nil {
		log.Fatalf("app: %v", err)
	}
	log.Printf("app (stdlib): listening on %s", app.Addr())
	if err := app.Serve(a.Handler(routes(a))); err != nil {
		log.Fatal(err)
	}
}

func routes(a *app.App) http.Handler {
	mux := http.NewServeMux()
	for _, r := range a.Routes {
		p := r.Path
		if p == "/" {
			p = "/{$}"
		}
		mux.Handle(r.Method+" "+p, r.Handler)
	}
	// GET /live/stream and POST /live/commands.
	a.World.Mount(mux, "/live")
	mux.Handle("GET /static/", app.Static())
	mux.Handle("GET /_templatic/", app.Assets())
	return mux
}
