// Package queue shows a shared task queue and server stats in live regions.
// The queue supports drag and arrow controls; its stats script formats a snapshot.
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
