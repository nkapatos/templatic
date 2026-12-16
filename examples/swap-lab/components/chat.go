package components

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/nkapatos/templatic/live"
)

// AuthCookie holds the demo login name; the world allowlists it for admission
// and reads it in sessionUser.
const AuthCookie = "lab_auth"

// Message is one chat line.
type Message struct {
	ID     int
	Author string
	Text   string
	At     time.Time
}

// Key is the message's collection key.
func (m Message) Key() string { return "m" + strconv.Itoa(m.ID) }

// PostIn is the chat form input.
type PostIn struct {
	Text string `json:"text"`
}

// Validate refuses an empty or overlong message.
func (in PostIn) Validate() error {
	var errs []error
	t := strings.TrimSpace(in.Text)
	switch {
	case t == "":
		errs = append(errs, live.Invalid("text", "write something"))
	case utf8.RuneCountInString(t) > 140:
		errs = append(errs, live.Invalid("text", "140 characters at most"))
	}
	return errors.Join(errs...)
}

// Post appends a message to the shared chat collection.
var Post = live.NewCommand[PostIn]("lab.post")

// Messages holds the shared chat collection and its id counter.
type Messages struct {
	coll *live.Collection[Message]
	next atomic.Int64
}

// NewMessages declares the rendered chat collection on w.
func NewMessages(w *live.World) *Messages {
	return &Messages{
		coll: live.NewCollection(w, "lab.messages", func(m Message) string { return m.Key() }).
			Renders(messageView).Elements("ol", "li").Tail().Limit(50),
	}
}

// Collection returns the rendered collection.
func (m *Messages) Collection() *live.Collection[Message] { return m.coll }

// Add appends one message.
func (m *Messages) Add(author, text string) error {
	return m.coll.Upsert(Message{
		ID:     int(m.next.Add(1)),
		Author: author,
		Text:   strings.TrimSpace(text),
		At:     time.Now(),
	})
}

// LoginName returns the valid demo user named by the request cookie, or "".
func LoginName(r *http.Request) string {
	c, err := r.Cookie(AuthCookie)
	if err != nil {
		return ""
	}
	name := c.Value
	if name != "alice" && name != "bob" {
		return ""
	}
	return name
}

// LoginOK reports whether name/password is one of the demo accounts.
func LoginOK(name, password string) bool {
	return (name == "alice" && password == "alice") || (name == "bob" && password == "bob")
}

// Admit is the world's admission check: pages without a user param connect;
// pages seeded with a user only while the request cookie names that user.
func Admit(r *http.Request, params map[string]string) bool {
	user, ok := params["user"]
	if !ok {
		return true
	}
	c, err := r.Cookie(AuthCookie)
	return err == nil && c.Value == user
}

// SessionUser returns the page token's user after checking it against the
// session's command request cookie.
func SessionUser(s *live.Session) (string, error) {
	if s == nil {
		return "", live.Status(http.StatusUnauthorized, "log in again")
	}
	user, ok := s.Params()["user"]
	if !ok || user == "" {
		return "", live.Status(http.StatusUnauthorized, "log in again")
	}
	c, ok := s.CommandRequest().Cookie(AuthCookie)
	if !ok || c.Value != user {
		return "", live.Status(http.StatusUnauthorized, "log in again")
	}
	return user, nil
}
