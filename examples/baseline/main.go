// Command baseline is a minimal site that exercises templatic's generator.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"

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
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(components.HomePage()))
	mux.Handle("GET /settings", templ.Handler(components.SettingsPage()))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))
	log.Printf("baseline: listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: templatic.App(nil, manifests, mux), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
