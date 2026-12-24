package main

import (
	"net/http"

	"github.com/nkapatos/templatic/templc"

	"testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templc.Handler(widgets.Page()))
	_ = mux
}
