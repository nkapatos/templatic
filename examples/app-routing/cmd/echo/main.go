// Command echo serves the app on echo v5.
package main

import (
	"log"
	"net/http"
	"regexp"

	"github.com/labstack/echo/v5"

	"examples/app-routing/internal/app"
)

func main() {
	a, err := app.New()
	if err != nil {
		log.Fatalf("app: %v", err)
	}
	log.Printf("app (echo): listening on %s", app.Addr())
	if err := app.Serve(a.Handler(routes(a))); err != nil {
		log.Fatal(err)
	}
}

// param turns net/http's {id} into echo's :id.
var param = regexp.MustCompile(`\{(\w+)\}`)

func routes(a *app.App) http.Handler {
	e := echo.New()
	// WrapHandler copies echo's path params into r.SetPathValue, where the
	// handlers and the form decoding read {id}.
	for _, rt := range a.Routes {
		e.Add(rt.Method, param.ReplaceAllString(rt.Path, ":$1"), echo.WrapHandler(rt.Handler))
	}
	e.GET("/live/stream", echo.WrapHandler(a.World.SSE()))
	e.POST("/live/commands", echo.WrapHandler(a.World.Commands()))
	e.GET("/static/*", echo.WrapHandler(app.Static()))
	e.GET("/_templatic/*", echo.WrapHandler(app.Assets()))
	return e
}
