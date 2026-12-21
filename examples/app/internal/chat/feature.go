package chat

import (
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templc"
	"github.com/nkapatos/templatic/ui"

	"examples/app/internal/page"
)

// keepMessages, keepEvents and keepEntries bound each room, the activity
// log and the board log, on the server and on every open page.
const (
	keepMessages = 20
	keepEvents   = 10
	keepEntries  = 10
)

// onChat reports whether a page at path is a chat room.
func onChat(path string) bool { return strings.HasPrefix(path, "/chat/") }

// Feature holds the handlers the app routes.
type Feature struct {
	Login     http.Handler // GET /login
	LoginPost http.Handler // POST /login
	Logout    http.Handler // POST /logout
	Index     http.Handler // GET /chat
	Room      http.Handler // GET /chat/{room}
	Post      http.Handler // POST /chat/{room}/messages
	Like      http.Handler // POST /chat/{room}/messages/{id}/like
	Delete    http.Handler // POST /chat/{room}/messages/{id}/delete
	Notice    http.Handler // POST /chat/{room}/notice
	Wave      http.Handler // POST /chat/{room}/wave
}

// feature is the rooms, the logs and the notice; the collections hold the
// items, so there is no store beside them.
type feature struct {
	w        *live.World
	logins   *Logins
	rooms    *live.CollectionFamily[Message]
	activity *live.Collection[Event]
	notice   *live.Cell[string]
	board    *live.Region
	next     atomic.Int64
	open     atomic.Int64

	mu      sync.Mutex
	entries []Entry
}

// Register declares the chat on w, logs chat pages that connect, resume
// and leave, logs the server clock every 15 seconds and returns the
// handlers; the world must admit with l.Admits.
func Register(w *live.World, l *Logins) *Feature {
	f := &feature{
		w:      w,
		logins: l,
		// Tail: a room reads top to bottom, new messages at the bottom.
		rooms: live.NewCollectionFamily(w, "chat.room", Message.Key).
			Renders(messageView).Elements("ol", "li").Tail().Limit(keepMessages).
			ItemAttrs(func(Message) templc.Attributes { return templc.Attributes{"class": messageClass} }),
		// No Tail: the newest event goes on top. The class comes from the item.
		activity: live.NewCollection(w, ActivityTopic, Event.Key).
			Renders(eventView).Elements("ul", "li").Limit(keepEvents).
			ItemAttrs(func(e Event) templc.Attributes { return templc.Attributes{"class": eventClass[e.Kind]} }),
		notice: live.NewCell(w, "chat.notice", "Welcome. No notice yet."),
	}
	f.board = w.Region("chat.board", func() templc.Component {
		f.mu.Lock()
		defer f.mu.Unlock()
		return boardView(slices.Clone(f.entries))
	})
	// Only chat pages count: the world serves every page of the app.
	w.OnConnect(func(s *live.Session) {
		if onChat(s.URL().Path) {
			f.log("join", fmt.Sprintf("a page connected (%d open)", f.open.Add(1)))
		}
	})
	w.OnResume(func(s *live.Session) {
		if onChat(s.URL().Path) {
			f.log("resume", "a page reconnected")
		}
	})
	w.OnDisconnect(func(s *live.Session) {
		if onChat(s.URL().Path) {
			f.log("leave", fmt.Sprintf("a page left (%d open)", f.open.Add(-1)))
		}
	})
	go f.tick(15 * time.Second)

	// room renders the room the URL names, or 404; postFailed and
	// noticeFailed re-render the form that was refused.
	room := func(rw http.ResponseWriter, r *http.Request, postFailed, noticeFailed ui.Option, status int) {
		name := r.PathValue("room")
		if !slices.Contains(Rooms, name) {
			page.ServeNotFound(rw, r, "There is no room "+name+".")
			return
		}
		u := userOf(r)
		templatic.SeedPage(r, live.TokenParam(userParam, u.Name))
		c := roomPage(u, name, f.room(name), f.activity, f.notice, f.board, postFailed, noticeFailed)
		templc.Handler(c, templc.WithStatus(status)).ServeHTTP(rw, r)
	}
	// Refused input renders the room again with 422 and the errors on the
	// form that posted; anything else is its status alone.
	postRefused := page.Refused(func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
		room(rw, r, failed, nil, status)
	})
	noticeRefused := page.Refused(func(rw http.ResponseWriter, r *http.Request, failed ui.Option, status int) {
		room(rw, r, nil, failed, status)
	})
	// gone answers a refused like or delete: the message is gone, or the
	// user may not delete it.
	gone := func(rw http.ResponseWriter, r *http.Request, err error) {
		if status := live.HTTPStatus(err); status != http.StatusNotFound {
			http.Error(rw, http.StatusText(status), status)
			return
		}
		page.ServeNotFound(rw, r, "That message is gone.")
	}

	Post.Handle(w, f.back(func(in PostIn) string { return in.Room }, f.post))
	Like.Handle(w, f.back(func(in MessageIn) string { return in.Room }, f.like))
	Delete.Handle(w, f.back(func(in MessageIn) string { return in.Room }, func(u User, in MessageIn) error {
		if err := requireAdmin(u); err != nil {
			return err
		}
		return f.remove(in)
	}))
	PostNotice.Handle(w, f.back(func(in NoticeIn) string { return in.Room }, func(u User, in NoticeIn) error {
		if err := requireAdmin(u); err != nil {
			return err
		}
		text := strings.TrimSpace(in.Text)
		f.notice.Set(text)
		f.add(Entry{Who: u.Name, What: "posted “" + text + "”"})
		return nil
	}))
	Wave.Handle(w, f.back(func(in WaveIn) string { return in.Room }, func(u User, _ WaveIn) error {
		f.add(Entry{Who: u.Name, What: "waved"})
		return nil
	}))

	return &Feature{
		Login: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			templc.Handler(loginPage("")).ServeHTTP(rw, r)
		}),
		LoginPost: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			id := l.login(r.PostFormValue("name"), r.PostFormValue("password"))
			if id == "" {
				templc.Handler(loginPage("Wrong name or password."), templc.WithStatus(http.StatusUnauthorized)).ServeHTTP(rw, r)
				return
			}
			http.SetCookie(rw, &http.Cookie{Name: Cookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
			http.Redirect(rw, r, roomURL(Rooms[0]), http.StatusSeeOther)
		}),
		Logout: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if c, err := r.Cookie(Cookie); err == nil {
				l.signOut(w, c.Value)
			}
			http.SetCookie(rw, &http.Cookie{Name: Cookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			http.Redirect(rw, r, "/login", http.StatusSeeOther)
		}),
		Index: http.RedirectHandler(roomURL(Rooms[0]), http.StatusSeeOther),
		Room: l.signedIn(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			room(rw, r, nil, nil, http.StatusOK)
		})),
		// The runtime enhances the forms; without JavaScript they post
		// natively to the same action. The user is the cookie's and the page's.
		Post:   l.signedIn(Post.Form(w, postRefused)),
		Like:   l.signedIn(Like.Form(w, gone)),
		Delete: l.signedIn(Delete.Form(w, gone)),
		Notice: l.signedIn(PostNotice.Form(w, noticeRefused)),
		Wave:   l.signedIn(Wave.Form(w, nil)),
	}
}

// room returns a room's collection; rooms are validated before this, so the
// name is in the topic grammar.
func (f *feature) room(name string) *live.Collection[Message] {
	c, err := f.rooms.Get(name)
	if err != nil {
		panic(err)
	}
	return c
}

// post adds u's message to its room on every page that shows the room.
func (f *feature) post(u User, in PostIn) error {
	m := Message{
		ID:     int(f.next.Add(1)),
		Room:   in.Room,
		Author: u.Name,
		Text:   strings.TrimSpace(in.Text),
		At:     time.Now(),
	}
	if err := f.room(m.Room).Upsert(m); err != nil {
		return err
	}
	f.log("post", m.Author+" posted in #"+m.Room)
	return nil
}

// like counts one more like; the message is re-rendered in place on every page.
func (f *feature) like(_ User, in MessageIn) error {
	held, err := f.room(in.Room).Update(in.ID, func(m Message) Message {
		m.Likes++
		return m
	})
	if err == nil && !held {
		return live.NotFound("no such message")
	}
	return err
}

// remove deletes the message from every page.
func (f *feature) remove(in MessageIn) error {
	room := f.room(in.Room)
	if _, ok := room.Get(in.ID); !ok {
		return live.NotFound("no such message")
	}
	return room.Remove(in.ID)
}

// log puts an activity event on top of the log on every page.
func (f *feature) log(kind, text string) {
	e := Event{ID: int(f.next.Add(1)), Kind: kind, Text: text, At: time.Now()}
	if err := f.activity.Upsert(e); err != nil {
		log.Printf("chat: activity: %v", err)
	}
}

// add puts e on top of the board log, keeping the last keepEntries, and
// redraws it.
func (f *feature) add(e Entry) {
	f.mu.Lock()
	f.entries = append([]Entry{e}, f.entries[:min(len(f.entries), keepEntries-1)]...)
	f.mu.Unlock()
	if err := f.w.Redraw(f.board.Name()); err != nil {
		log.Printf("chat: redraw: %v", err)
	}
}

// tick logs the server's clock every d, with no request behind it.
func (f *feature) tick(d time.Duration) {
	for now := range time.Tick(d) {
		f.log("tick", "server clock "+now.Format("15:04:05"))
	}
}

// back runs do as the form's user and sends the browser back to the room.
func (f *feature) back[In any](room func(In) string, do func(User, In) error) func(*live.Session, In) (any, error) {
	return func(s *live.Session, in In) (any, error) {
		u, err := f.logins.sessionUser(s)
		if err != nil {
			return nil, err
		}
		if err := do(u, in); err != nil {
			return nil, err
		}
		return live.Redirect(roomURL(room(in))), nil
	}
}
