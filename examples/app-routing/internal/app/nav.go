package app

import (
	"encoding/json/v2"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/nkapatos/templatic/live"
)

// navSettled accepts the post-swap notification from the experimental swap
// module: the page already rendered through its normal handler, so this only
// records the session's new URL (validated as a same-origin path).
func navSettled(w *live.World) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			http.Error(rw, "bad body", http.StatusBadRequest)
			return
		}
		var in struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			http.Error(rw, "bad json", http.StatusBadRequest)
			return
		}
		if in.Path == "" || in.Path[0] != '/' || strings.HasPrefix(in.Path, "//") || strings.ContainsAny(in.Path, "\r\n") {
			http.Error(rw, "path must be a same-origin path", http.StatusBadRequest)
			return
		}
		if s := w.SessionFor(r); s != nil {
			s.SetURL(in.Path)
		}
		log.Printf("app-routing: navigation settled on %s", in.Path)
		rw.WriteHeader(http.StatusNoContent)
	})
}
