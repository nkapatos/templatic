// Command script-style is a small example with <script> and <style> tags in
// .templ components.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"

	"examples/script-style/components"
)

const distDir = ".templatic/dist"

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	manifests, err := templatic.ManifestFor(os.Getenv("TC_MODE"), distDir)
	if err != nil {
		log.Fatalf("script-style: %v (run `go tool templatic generate` first)", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(components.Page()))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))
	log.Printf("script-style: listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: templatic.App(nil, manifests, mux), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
