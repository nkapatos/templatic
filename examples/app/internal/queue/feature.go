package queue

import (
	"log"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/nkapatos/templatic/live"
)

var errNoTask = live.Invalid("id", "no such task")

// Feature holds the handlers the app routes.
type Feature struct {
	Page http.Handler // GET /queue
	Move http.Handler // POST /queue/move
}

// board is the shared queue and stats, each a world region.
type board struct {
	w     *live.World
	queue *live.Region
	stats *live.Region

	mu    sync.Mutex
	tasks []Task
	s     Stats
}

// Register declares the queue and stats regions on w, handles the sortable
// hook's Move send, starts the stats ticker and returns the handlers.
func Register(w *live.World) *Feature {
	now := time.Now()
	b := &board{w: w, s: Stats{Revenue: 1234.5, Currency: "EUR", Visitors: 9876, Reordered: now, Now: now}}
	for _, t := range [][2]string{{"docs", "Write the docs"}, {"tests", "Fix flaky tests"}, {"tag", "Tag v0.1.0"}, {"notes", "Publish release notes"}, {"party", "Celebrate"}} {
		b.tasks = append(b.tasks, Task{ID: t[0], Title: t[1]})
	}
	b.queue = w.Region("queue.tasks", func() templ.Component { return tasksView(b.allTasks()) })
	b.stats = w.Region("queue.stats", func() templ.Component { return statsView(b.allStats()) })
	Move.Handle(w, func(_ *live.Session, in MoveIn) (any, error) {
		return nil, b.move(in)
	})
	go b.tick(2 * time.Second)

	return &Feature{
		Page: templ.Handler(queuePage(b.queue, b.stats)),
		// The arrows cannot send a bad input, so a refusal is plain text.
		Move: Move.Form(w, func(_ *http.Request, _ *live.Session, in MoveIn) (live.Next, error) {
			if err := b.move(in); err != nil {
				return nil, err
			}
			return live.Redirect("/queue"), nil
		}, nil),
	}
}

func (b *board) allTasks() []Task {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.tasks)
}

func (b *board) allStats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.s
}

// move is Move's step for the forms and the sortable hook. To is clamped to the
// queue, so a stale index from a page that missed a redraw still lands somewhere valid.
func (b *board) move(in MoveIn) error {
	b.mu.Lock()
	i := slices.IndexFunc(b.tasks, func(t Task) bool { return t.ID == in.ID })
	if i < 0 {
		b.mu.Unlock()
		return errNoTask
	}
	t := b.tasks[i]
	b.tasks = slices.Insert(slices.Delete(b.tasks, i, i+1), min(max(in.To, 0), len(b.tasks)-1), t)
	b.s.Reordered = time.Now()
	b.mu.Unlock()
	b.redraw(b.queue, b.stats)
	return nil
}

// tick changes the stats every interval; it never returns.
func (b *board) tick(interval time.Duration) {
	for range time.Tick(interval) {
		b.mu.Lock()
		b.s.Revenue += float64(rand.IntN(5000)) / 100
		b.s.Visitors += rand.IntN(20)
		b.s.Now = time.Now()
		b.mu.Unlock()
		b.redraw(b.stats)
	}
}

func (b *board) redraw(rs ...*live.Region) {
	for _, r := range rs {
		if err := b.w.Redraw(r.Name()); err != nil {
			log.Printf("queue: redraw %s: %v", r.Name(), err)
		}
	}
}
