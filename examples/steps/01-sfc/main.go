package main

import (
	"log"
	"net/http"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"
)

func main() {
	manifests, err := templatic.ManifestFor("", ".templatic/dist")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", http.FileServer(http.Dir(".templatic/dist"))))
	mux.Handle("GET /{$}", templ.Handler(page()))
	log.Println("listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", templatic.WithAssets(manifests)(mux)))
}
