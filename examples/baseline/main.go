// Command baseline is a minimal site that exercises templatic's generator.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templ"
	"github.com/nkapatos/templatic/templc"

	"example.com/baseline/components"
)

const distDir = ".templatic/dist"

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	manifests, err := templatic.ManifestFor(os.Getenv("TC_MODE"), distDir)
	if err != nil {
		log.Fatalf("baseline: %v (run `go tool templatic generate` first)", err)
	}
	w := live.NewWorld()
	manifests.Notify(w)
	count := live.NewCell(w, "live.count", 0)
	go func() {
		for range time.Tick(time.Second) {
			count.Update(func(v int) int { return v + 1 })
		}
	}()
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templc.Handler(components.HomePage()))
	mux.Handle("GET /about", templc.Handler(components.AboutPage()))
	mux.Handle("GET /settings", templc.Handler(components.SettingsPage()))
	mux.Handle("GET /live", templc.Handler(components.LivePage(count)))
	mux.Handle("GET /static", templ.Handler(components.StaticPage()))
	w.Mount(mux, "/live")
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))
	log.Printf("baseline: listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: templatic.App(w, manifests, mux), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
