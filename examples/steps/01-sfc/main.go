package main

import (
	"log"
	"net/http"

	"github.com/nkapatos/templatic/templ"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir(".templatic/dist"))))
	mux.Handle("GET /{$}", templ.Handler(page()))
	log.Println("listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
