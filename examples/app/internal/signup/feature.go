package signup

import (
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/ui"

	"examples/app/internal/page"
)

// Feature holds the handlers the app routes.
type Feature struct {
	Page http.Handler // GET /signup
	Post http.Handler // POST /signup
}

// users holds the usernames taken so far.
type users struct {
	mu    sync.Mutex
	names []string
	taken *live.Cell[string] // names joined, for ui.Cell
}

// Register declares the taken-names cell on w with ada and grace taken,
// handles the island's SignUp send and returns the handlers.
func Register(w *live.World) *Feature {
	names := []string{"ada", "grace"}
	u := &users{names: names, taken: live.NewCell(w, "signup.taken", strings.Join(names, ", "))}
	SignUp.Handle(w, func(_ *live.Session, in In) (any, error) {
		return nil, u.add(in)
	})
	props := FormProps{Plans: Plans}
	return &Feature{
		Page: templ.Handler(signupPage(props, nil, u.taken)),
		// The plain form: success redirects back, refused input renders the
		// page again with 422.
		Post: SignUp.Form(w,
			func(_ *http.Request, _ *live.Session, in In) (live.Next, error) {
				if err := u.add(in); err != nil {
					return nil, err
				}
				return live.Redirect("/signup"), nil
			},
			page.Refused(func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
				templ.Handler(signupPage(props, failed, u.taken), templ.WithStatus(status)).ServeHTTP(rw, r)
			})),
	}
}

// add takes in.Username, refusing one that is taken; both transports call it.
func (u *users) add(in In) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if slices.Contains(u.names, in.Username) {
		return live.Invalid("username", "that name is taken")
	}
	u.names = append(u.names, in.Username)
	u.taken.Set(strings.Join(u.names, ", "))
	return nil
}
