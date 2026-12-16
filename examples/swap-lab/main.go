// Command swap-lab is a clean experiment for body-swap navigation: auth with
// token params, a rendered collection, a validated form, a hooks island bound
// to a live cell, generated page modules, and Idiomorph swapping.
package main

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/ui"

	"examples/swap-lab/components"
)

// distDir is where `templatic generate` writes the bundle and tc.json.
const distDir = ".templatic/dist"

func main() {
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}

	opts := []live.Option{
		live.WithAdmit(components.Admit),
		live.WithRequestCookies(components.AuthCookie),
	}
	if key := os.Getenv("TC_KEY"); key != "" {
		opts = append(opts, live.WithKey([]byte(key)))
	}
	w := live.NewWorld(opts...)
	homeCell := live.NewCell(w, "lab.home", 0)
	aboutCell := live.NewCell(w, "lab.about", 0)
	chipCell := live.NewCell(w, "lab.chip", 0)
	noteCell := live.NewCell(w, "lab.note", "(none yet)")
	messages := components.NewMessages(w)
	go func() {
		for range time.Tick(time.Second) {
			homeCell.Update(func(v int) int { return v + 1 })
			aboutCell.Update(func(v int) int { return v + 1 })
			chipCell.Update(func(v int) int { return v + 1 })
		}
	}()

	manifests, err := templatic.ManifestFor(os.Getenv("TC_MODE"), distDir)
	if err != nil {
		log.Fatalf("swap-lab: %v (run `go tool templatic generate` first)", err)
	}
	manifests.Notify(w)
	defer manifests.Close()

	render := func(rw http.ResponseWriter, r *http.Request, c templ.Component) {
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(c).ServeHTTP(rw, r)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Home(manifests.Current(), r.URL.Path, homeCell))
	})
	mux.HandleFunc("GET /about", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.About(manifests.Current(), r.URL.Path, aboutCell))
	})
	mux.HandleFunc("GET /items/{id}", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Item(manifests.Current(), r.URL.Path, r.PathValue("id")))
	})
	mux.HandleFunc("GET /plain", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Plain(manifests.Current(), r.URL.Path))
	})
	mux.HandleFunc("GET /plain/next", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.PlainNext(manifests.Current(), r.URL.Path))
	})
	mux.HandleFunc("GET /broken", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(components.NotFound(manifests.Current(), r.URL.Path), templ.WithStatus(http.StatusNotFound)).ServeHTTP(rw, r)
	})

	components.Bump.Handle(w, func(_ *live.Session, in components.BumpIn) (any, error) {
		if in.By == 0 {
			in.By = 1
		}
		homeCell.Update(func(v int) int { return v + in.By })
		return live.At(fmt.Sprintf("/?step=%d", homeCell.Get())), nil
	})
	mux.Handle("POST /bump", components.Bump.Form(w, nil))

	// Validated form with native fallback.
	components.Note.Handle(w, func(_ *live.Session, in components.NoteIn) (any, error) {
		noteCell.Set(strings.TrimSpace(in.Text))
		return nil, nil
	})
	notesRefused := func(rw http.ResponseWriter, r *http.Request, err error) {
		if len(live.InputErrors(err)) == 0 {
			status := live.HTTPStatus(err)
			http.Error(rw, http.StatusText(status), status)
			return
		}
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(components.Notes(manifests.Current(), r.URL.Path, noteCell, ui.Failed(r, err)), templ.WithStatus(http.StatusUnprocessableEntity)).ServeHTTP(rw, r)
	}
	mux.HandleFunc("GET /notes", func(rw http.ResponseWriter, r *http.Request) {
		render(rw, r, components.Notes(manifests.Current(), r.URL.Path, noteCell, nil))
	})
	mux.Handle("POST /notes", components.Note.Form(w, notesRefused))

	// Login/logout with a native form POST and an admitted chat page seeded
	// with the page token's user param.
	loginPage := func(rw http.ResponseWriter, r *http.Request, message string, status int) {
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(components.Login(manifests.Current(), r.URL.Path, message), templ.WithStatus(status)).ServeHTTP(rw, r)
	}
	mux.HandleFunc("GET /login", func(rw http.ResponseWriter, r *http.Request) {
		loginPage(rw, r, "", http.StatusOK)
	})
	mux.HandleFunc("POST /login", func(rw http.ResponseWriter, r *http.Request) {
		name, pass := r.PostFormValue("name"), r.PostFormValue("password")
		if !components.LoginOK(name, pass) {
			loginPage(rw, r, "Wrong name or password.", http.StatusUnauthorized)
			return
		}
		http.SetCookie(rw, &http.Cookie{Name: components.AuthCookie, Value: name, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(rw, r, "/chat", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /logout", func(rw http.ResponseWriter, r *http.Request) {
		user := components.LoginName(r)
		http.SetCookie(rw, &http.Cookie{Name: components.AuthCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		if user != "" {
			w.EndSessions(func(s *live.Session) bool {
				c, ok := s.Request().Cookie(components.AuthCookie)
				return ok && c.Value == user
			})
		}
		http.Redirect(rw, r, "/login", http.StatusSeeOther)
	})

	renderChat := func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
		user := components.LoginName(r)
		if user == "" {
			http.Redirect(rw, r, "/login", http.StatusSeeOther)
			return
		}
		templatic.SeedPage(r, live.TokenParam("user", user))
		rw.Header().Set("Cache-Control", "no-cache")
		templ.Handler(components.Chat(manifests.Current(), r.URL.Path, user, messages.Collection(), failed), templ.WithStatus(status)).ServeHTTP(rw, r)
	}
	mux.HandleFunc("GET /chat", func(rw http.ResponseWriter, r *http.Request) {
		renderChat(rw, r, nil, http.StatusOK)
	})
	mux.HandleFunc("GET /chat/other", func(rw http.ResponseWriter, r *http.Request) {
		renderChat(rw, r, nil, http.StatusOK)
	})
	components.Post.Handle(w, func(s *live.Session, in components.PostIn) (any, error) {
		user, err := components.SessionUser(s)
		if err != nil {
			return nil, err
		}
		if err := messages.Add(user, in.Text); err != nil {
			return nil, err
		}
		return nil, nil
	})
	chatRefused := func(rw http.ResponseWriter, r *http.Request, err error) {
		if len(live.InputErrors(err)) == 0 {
			status := live.HTTPStatus(err)
			http.Error(rw, http.StatusText(status), status)
			return
		}
		renderChat(rw, r, ui.Failed(r, err), http.StatusUnprocessableEntity)
	}
	mux.Handle("POST /chat", components.Post.Form(w, chatRefused))

	// The post-swap notification: session metadata (URL) sync only.
	mux.HandleFunc("POST /_nav/settled", func(rw http.ResponseWriter, r *http.Request) {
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
		log.Printf("swap-lab: navigation settled on %s", in.Path)
		rw.WriteHeader(http.StatusNoContent)
	})

	w.Mount(mux, "/live")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("public"))))
	mux.Handle("GET /_templatic/", http.StripPrefix("/_templatic/", templatic.Assets(distDir)))

	log.Printf("swap-lab: listening on %s", addr)
	srv := &http.Server{
		Addr:              addr,
		Handler:           templatic.App(w, manifests, mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
