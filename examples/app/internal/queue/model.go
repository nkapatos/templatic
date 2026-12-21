// Package queue is the /queue page: a shared task queue that
// SortableJS drags through a hook, with arrow forms that work without
// JavaScript, and stats the Intl hook formats in the browser's locale.
// Both are world regions.
package queue

import (
	"time"

	"github.com/nkapatos/templatic/live"
)

// Task is one entry of the shared queue.
type Task struct {
	ID    string
	Title string
}

// MoveIn moves the task ID to position To (0-based) of the queue.
type MoveIn struct {
	ID string `json:"id"`
	To int    `json:"to"`
}

// Move reorders a task after a drag or an up/down form submission.
var Move = live.NewCommand[MoveIn]("queue.move")

// Stats holds the queue metrics rendered in the browser's locale.
type Stats struct {
	Revenue   float64
	Currency  string
	Visitors  int
	Reordered time.Time
	Now       time.Time
}
