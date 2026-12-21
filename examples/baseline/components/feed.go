package components

import "strconv"

// FeedItem is one row of the baseline live feed.
type FeedItem struct {
	ID   int
	Text string
}

// Key is the item's collection key.
func (f FeedItem) Key() string { return "f" + strconv.Itoa(f.ID) }
