// Command bootstrap serves a page styled by Bootstrap from npm.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/templc"
)

const distDir = ".templatic/dist"

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	manifest, err := templatic.ManifestFor(os.Getenv("TC_MODE"), distDir)
	if err != nil {
		log.Fatalf("bootstrap: %v (run npm run generate first)", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templc.Handler(Home()))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))

	server := &http.Server{Addr: addr, Handler: templatic.WithAssets(manifest)(mux), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("bootstrap: listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
