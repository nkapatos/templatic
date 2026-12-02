// Package chat is the chat rooms behind a login: messages and an activity
// log as live collections, a notice only admins post, and a board log.
package chat

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nkapatos/templatic/live"
)

// Rooms are the chat rooms, in display order; a room outside it is a 404.
var Rooms = []string{"general", "random"}

// User is a signed-in account; Admin decides which commands it may run.
type User struct {
	Name  string
	Admin bool
}

// Role names the user's role for display.
func (u User) Role() string {
	if u.Admin {
		return "admin"
	}
	return "viewer"
}

// Message is one chat line.
type Message struct {
	ID     int
	Room   string
	Author string
	Text   string
	At     time.Time
	Likes  int
}

// Key is the message's item key, unique across rooms.
func (m Message) Key() string { return "m" + strconv.Itoa(m.ID) }

// PostIn is Post's input; the author is the signed-in user.
type PostIn struct {
	// Room is the {room} route wildcard.
	Room string `json:"room"`
	Text string `json:"text"`
}

// Validate refuses an unknown room and an empty or long message.
func (in PostIn) Validate() error {
	var errs []error
	if !slices.Contains(Rooms, in.Room) {
		errs = append(errs, live.Invalid("", "unknown room"))
	}
	switch t := strings.TrimSpace(in.Text); {
	case t == "":
		errs = append(errs, live.Invalid("text", "write something"))
	case utf8.RuneCountInString(t) > 280:
		errs = append(errs, live.Invalid("text", "280 characters at most"))
	}
	return errors.Join(errs...)
}

// Post adds a message to a room.
var Post = live.NewCommand[PostIn]("chat.post")

// MessageIn names one message, for Like and Delete.
type MessageIn struct {
	Room string `json:"room"`
	ID   string `json:"id"`
}

// Validate refuses an unknown room or an empty id.
func (in MessageIn) Validate() error {
	if !slices.Contains(Rooms, in.Room) || in.ID == "" {
		return live.Invalid("", "no such message")
	}
	return nil
}

// Like adds a like to a message: an update of an item already on the page.
var Like = live.NewCommand[MessageIn]("chat.like")

// Delete removes a message from its room on every page; admins only.
var Delete = live.NewCommand[MessageIn]("chat.delete")

// NoticeIn is PostNotice's input.
type NoticeIn struct {
	// Room is the {room} route wildcard, where the browser returns to.
	Room string `json:"room"`
	Text string `json:"text"`
}

// Validate refuses an unknown room and an empty or long notice.
func (in NoticeIn) Validate() error {
	var errs []error
	if !slices.Contains(Rooms, in.Room) {
		errs = append(errs, live.Invalid("", "unknown room"))
	}
	switch t := strings.TrimSpace(in.Text); {
	case t == "":
		errs = append(errs, live.Invalid("text", "write a notice"))
	case utf8.RuneCountInString(t) > 120:
		errs = append(errs, live.Invalid("text", "120 characters at most"))
	}
	return errors.Join(errs...)
}

// PostNotice replaces the notice every room shows; admins only.
var PostNotice = live.NewCommand[NoticeIn]("chat.notice")

// WaveIn is Wave's input: only the room the browser returns to.
type WaveIn struct {
	// Room is the {room} route wildcard.
	Room string `json:"room"`
}

// Validate refuses an unknown room.
func (in WaveIn) Validate() error {
	if !slices.Contains(Rooms, in.Room) {
		return live.Invalid("", "unknown room")
	}
	return nil
}

// Wave adds a line to the board log; any signed-in user.
var Wave = live.NewCommand[WaveIn]("chat.wave")

// Event is one line of the activity log.
type Event struct {
	ID   int
	Kind string // "post", "tick", "join", "resume" or "leave"
	Text string
	At   time.Time
}

// Key is the event's item key.
func (e Event) Key() string { return "e" + strconv.Itoa(e.ID) }

// Entry is one line of the board log.
type Entry struct {
	Who  string
	What string
}

// ActivityTopic is the activity log's collection topic.
const ActivityTopic = "chat.activity"

func roomURL(room string) string { return "/chat/" + room }

func messageURL(m Message) string { return roomURL(m.Room) + "/messages/" + m.Key() }
