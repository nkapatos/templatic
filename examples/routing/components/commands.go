package components

import "github.com/nkapatos/templatic/live"

// BumpIn is the input of Bump: how much to add to the home cell.
type BumpIn struct {
	By int `json:"by"`
}

// Bump adds By to the home cell and moves the session URL with a query.
var Bump = live.NewCommand[BumpIn]("routing.bump")
