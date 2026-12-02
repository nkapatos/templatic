package page

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// ThemeCookie names the cookie that holds the chosen theme; the theme hook
// writes it and the server reads it.
const ThemeCookie = "theme"

// themeMaxAge is how long the theme cookie lives.
const themeMaxAge = 365 * 24 * time.Hour

// Info is what the layout needs from the request.
type Info struct {
	Theme string // "light" or "dark"
	Path  string // the request URI, where the no-JS theme form returns to
}

type infoKey struct{}

// Middleware puts the request's Info in its context for the layout.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		theme := "light"
		if c, err := r.Cookie(ThemeCookie); err == nil && c.Value == "dark" {
			theme = "dark"
		}
		in := Info{Theme: theme, Path: r.URL.RequestURI()}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), infoKey{}, in)))
	})
}

// From returns the Info Middleware stored, or a light theme at "/".
func From(ctx context.Context) Info {
	if in, ok := ctx.Value(infoKey{}).(Info); ok {
		return in
	}
	return Info{Theme: "light", Path: "/"}
}

// SetTheme is the no-JS theme form's handler: it stores the theme cookie
// and sends the browser back to the page it came from.
func SetTheme(w http.ResponseWriter, r *http.Request) {
	theme := r.FormValue("theme")
	if theme != "light" && theme != "dark" {
		http.Error(w, "theme must be light or dark", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: ThemeCookie, Value: theme, Path: "/",
		MaxAge: int(themeMaxAge.Seconds()), SameSite: http.SameSiteLaxMode,
	})
	back := r.FormValue("back")
	// Only a same-app path: "//host" and "/\host" are other origins.
	if !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") || strings.HasPrefix(back, "/\\") {
		back = "/"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// ThemeArgs are the theme hook's arguments; client/theme.ts declares the
// same shape by hand.
type ThemeArgs struct {
	Cookie string `json:"cookie"`
	MaxAge int    `json:"maxAge"`
}

func themeArgs() ThemeArgs {
	return ThemeArgs{Cookie: ThemeCookie, MaxAge: int(themeMaxAge.Seconds())}
}

// other is the theme the toggle switches to.
func other(theme string) string {
	if theme == "dark" {
		return "light"
	}
	return "dark"
}

// current reports whether href is the navigation entry for path.
func current(href, path string) bool {
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if href == "/" {
		return path == "/"
	}
	return path == href || strings.HasPrefix(path, href+"/")
}
