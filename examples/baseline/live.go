package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"

	"example.com/baseline/components"
)

func mountLive(mux *http.ServeMux, w *live.World) {
	count := live.NewCell(w, "live.count", 0)
	total := live.NewCell(w, "live.total", 0)
	components.Add.Handle(w, func(_ *live.Session, in components.AddInput) (any, error) {
		total.Update(func(v int) int { return v + in.Amount })
		return nil, nil
	})
	feed := live.NewCollection(w, "live.feed", components.FeedItem.Key).
		Renders(components.FeedRow).Elements("ul", "li").Limit(5)
	next := 0
	addFeed := func() {
		next++
		if err := feed.Upsert(components.FeedItem{ID: next, Text: fmt.Sprintf("tick %d", next)}); err != nil {
			log.Printf("baseline: feed: %v", err)
		}
	}
	for range 3 {
		addFeed()
	}
	go func() {
		for range time.Tick(time.Second) {
			count.Update(func(v int) int { return v + 1 })
			addFeed()
		}
	}()
	mux.Handle("GET /live", templc.Handler(components.LivePage(count, feed, total, live.FormState{})))
	mux.Handle("POST /live", components.Add.Form(w, func(rw http.ResponseWriter, r *http.Request, err error) {
		state := live.RejectedForm(r, err)
		if !state.Rejected() {
			status := live.HTTPStatus(err)
			http.Error(rw, http.StatusText(status), status)
			return
		}
		templc.Handler(components.LivePage(count, feed, total, state), templc.WithStatus(http.StatusUnprocessableEntity)).ServeHTTP(rw, r)
	}))
}

func mountBrowse(mux *http.ServeMux, w *live.World) {
	mux.HandleFunc("GET /browse", func(rw http.ResponseWriter, r *http.Request) {
		templc.Handler(components.BrowsePage(r.URL.Query().Get("q"))).ServeHTTP(rw, r)
	})
	mux.HandleFunc("GET /live-browse", func(rw http.ResponseWriter, r *http.Request) {
		view := components.BrowseView{Query: r.URL.Query().Get("q"), Updated: time.Now().Format(time.TimeOnly)}
		templc.Handler(components.LiveBrowsePage(view)).ServeHTTP(rw, r)
	})
	go func() {
		for now := range time.Tick(time.Second) {
			if err := components.BrowseRegion.Refresh(w, func(s *live.Session) (components.BrowseView, bool) {
				u := s.URL()
				return components.BrowseView{Query: u.Query().Get("q"), Updated: now.Format(time.TimeOnly)}, u.Path == "/live-browse"
			}); err != nil {
				log.Printf("baseline: live browse: %v", err)
			}
		}
	}()
}
