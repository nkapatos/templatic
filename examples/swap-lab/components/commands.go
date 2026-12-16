package components

import (
	"strings"
	"unicode/utf8"

	"github.com/nkapatos/templatic/live"
)

// BumpIn is the input of Bump: how much to add to the home cell.
type BumpIn struct {
	By int `json:"by"`
}

// Bump adds By to the home cell and moves the session URL with a query.
var Bump = live.NewCommand[BumpIn]("lab.bump")

// NoteIn is the validated note form input.
type NoteIn struct {
	Text string `json:"text"`
}

// Validate refuses an empty or overlong note.
func (in NoteIn) Validate() error {
	t := strings.TrimSpace(in.Text)
	switch {
	case t == "":
		return live.Invalid("text", "write a note")
	case utf8.RuneCountInString(t) > 20:
		return live.Invalid("text", "20 characters at most")
	}
	return nil
}

// Note stores the validated note in a live cell.
var Note = live.NewCommand[NoteIn]("lab.note")
