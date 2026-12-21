// Package items is the list feature: its command, its live state and the
// handlers the app mounts on its router.
package items

import (
	"net/http"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"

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
	LikeForm http.Handler // POST /items/{id}/like, enhanced with a native fallback
}

// Register declares the likes on w and returns the handlers.
func Register(w *live.World) *Feature {
	likes := live.NewCellFamily(w, "likes", 0)
	// Catalog ids are fixed and valid topics, so resolve their cells once at startup.
	likesByID := make(map[string]*live.Cell[int], len(catalog))
	for _, it := range catalog {
		c, err := likes.Get(it.ID)
		if err != nil {
			panic("items: catalog id " + it.ID + ": " + err.Error())
		}
		likesByID[it.ID] = c
	}
	like := func(id string) error {
		c, ok := likesByID[id]
		if !ok {
			return live.NotFound("no item " + id)
		}
		c.Update(func(n int) int { return n + 1 })
		return nil
	}
	Like.Handle(w, func(_ *live.Session, in LikeIn) (any, error) {
		if err := like(in.ID); err != nil {
			return nil, err
		}
		return live.Redirect("/items/" + in.ID), nil
	})
	return &Feature{
		List: templc.Handler(List(catalog, likesByID)),
		Show: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			id := r.PathValue("id")
			it, ok := find(id)
			if !ok {
				page.ServeNotFound(rw, r, "There is no item "+id+".")
				return
			}
			templc.Handler(Detail(it, likesByID[id])).ServeHTTP(rw, r)
		}),
		LikeForm: Like.Form(w, nil),
	}
}
