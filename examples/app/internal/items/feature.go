// Package items is the list feature: its command, its live state and the
// handlers the app mounts on its router.
package items

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic/live"

	"examples/app/internal/page"
)

// LikeIn is the input of Like; the route's {id} fills it.
type LikeIn struct {
	ID string `json:"id"`
}

// Validate refuses an empty id.
func (in LikeIn) Validate() error {
	if in.ID == "" {
		return live.Invalid("id", "no item")
	}
	return nil
}

// Like adds one like to an item.
var Like = live.NewCommand[LikeIn]("item.like")

// Feature holds the handlers the app routes; each reads {id} with
// r.PathValue, so the router must set it.
type Feature struct {
	List     http.Handler // GET /
	Show     http.Handler // GET /items/{id}
	LikeForm http.Handler // POST /items/{id}/like, Like with and without JavaScript
}

// Register declares the likes on w and returns the handlers.
func Register(w *live.World) *Feature {
	likes := live.NewCellFamily(w, "likes", 0)
	like := func(id string) error {
		if _, ok := find(id); !ok {
			return live.NotFound("no item " + id)
		}
		likes.Get(id).Update(func(n int) int { return n + 1 })
		return nil
	}
	return &Feature{
		List: templ.Handler(List(catalog, likes)),
		Show: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			it, ok := find(id)
			if !ok {
				page.ServeNotFound(rw, r, "There is no item "+id+".")
				return
			}
			templ.Handler(Detail(it, likes.Get(id))).ServeHTTP(rw, r)
		}),
		LikeForm: Like.Form(w, func(_ *http.Request, _ *live.Session, in LikeIn) (live.Next, error) {
			if err := like(in.ID); err != nil {
				return nil, err
			}
			return live.Redirect("/items/" + in.ID), nil
		}, nil),
	}
}
