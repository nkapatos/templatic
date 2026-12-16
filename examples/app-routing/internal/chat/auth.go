package chat

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"sync"

	"github.com/nkapatos/templatic/live"
)

// Cookie is the login cookie; the world must allowlist it with
// live.WithRequestCookies so Logout can find the browser's open pages.
const Cookie = "auth"

// userParam is the page-token param that attests the page's user.
const userParam = "user"

// account is a demo user: a plain password, never do this in a real app.
type account struct {
	password string
	admin    bool
}

// Logins holds the demo users and the signed-in browsers.
type Logins struct {
	users map[string]account

	mu     sync.Mutex
	active map[string]string // cookie value to name
}

// NewLogins returns the demo accounts alice (admin) and bob (viewer).
func NewLogins() *Logins {
	return &Logins{
		users: map[string]account{
			"alice": {password: "alice", admin: true},
			"bob":   {password: "bob"},
		},
		active: map[string]string{},
	}
}

// Admits is the world's admit check: a page with no user connects; any
// other only while its request is signed in as the page's user.
func (l *Logins) Admits(r *http.Request, params map[string]string) bool {
	name, ok := params[userParam]
	if !ok {
		return true
	}
	u, ok := l.fromRequest(r)
	return ok && u.Name == name
}

// login checks the password and returns a new cookie value, or "".
func (l *Logins) login(name, password string) string {
	a, ok := l.users[name]
	if !ok || subtle.ConstantTimeCompare([]byte(a.password), []byte(password)) != 1 {
		return ""
	}
	id := rand.Text()
	l.mu.Lock()
	l.active[id] = name
	l.mu.Unlock()
	return id
}

// signOut forgets the login and ends the open pages of that browser.
func (l *Logins) signOut(w *live.World, id string) {
	l.mu.Lock()
	delete(l.active, id)
	l.mu.Unlock()
	w.EndSessions(func(s *live.Session) bool {
		c, ok := s.Request().Cookie(Cookie)
		return ok && c.Value == id
	})
}

// lookup returns the user a cookie value is signed in as.
func (l *Logins) lookup(id string) (User, bool) {
	l.mu.Lock()
	name, ok := l.active[id]
	l.mu.Unlock()
	if !ok {
		return User{}, false
	}
	return User{Name: name, Admin: l.users[name].admin}, true
}

// fromRequest returns the user r's login cookie names.
func (l *Logins) fromRequest(r *http.Request) (User, bool) {
	c, err := r.Cookie(Cookie)
	if err != nil {
		return User{}, false
	}
	return l.lookup(c.Value)
}

type userKey struct{}

// signedIn serves next with the request's user in the context; without a
// login it redirects a GET to /login and refuses anything else with 401.
func (l *Logins) signedIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		u, ok := l.fromRequest(r)
		if !ok {
			if r.Method == http.MethodGet {
				http.Redirect(rw, r, "/login", http.StatusSeeOther)
				return
			}
			http.Error(rw, "log in again", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(rw, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	})
}

// userOf returns the user signedIn put in r's context.
func userOf(r *http.Request) User {
	u, _ := r.Context().Value(userKey{}).(User)
	return u
}

// sessionUser returns the signed-in user of s's command request, refused with
// 401 when the page that posted the form was opened as someone else.
func (l *Logins) sessionUser(s *live.Session) (User, error) {
	if s == nil {
		return User{}, live.Status(http.StatusUnauthorized, "log in again")
	}
	c, ok := s.CommandRequest().Cookie(Cookie)
	if !ok {
		return User{}, live.Status(http.StatusUnauthorized, "log in again")
	}
	u, ok := l.lookup(c.Value)
	if !ok || u.Name != s.Params()[userParam] {
		return User{}, live.Status(http.StatusUnauthorized, "log in again")
	}
	return u, nil
}

// requireAdmin refuses a non-admin with 403.
func requireAdmin(u User) error {
	if !u.Admin {
		return live.Status(http.StatusForbidden, "admins only")
	}
	return nil
}
