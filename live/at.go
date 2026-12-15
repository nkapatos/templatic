package live

import "strings"

// Next is where a command sends the page after success: At, Replace or Redirect.
type Next interface{ nextURL() string }

// At declares that a successful command leaves the session at url; url must be a
// same-app path starting with "/", else it panics.
func At(url string) Push { return Push{url: sameApp("At", url)} }

// Replace is At for a command that only refines the current page, such as a
// search or sort: the client replaces the history entry instead of adding one.
// url follows the same rule as At.
func Replace(url string) Push { return Push{url: sameApp("Replace", url), replace: true} }

// Redirect declares a navigation after a successful form POST; url must be a
// same-app path starting with "/", else it panics.
func Redirect(url string) Next { return redirect{url: sameApp("Redirect", url)} }

func sameApp(fn, url string) string {
	if !strings.HasPrefix(url, "/") || strings.HasPrefix(url, "//") || strings.Contains(url, "://") {
		panic("live: " + fn + " URL must be same-app relative (a leading /, no scheme or host): " + url)
	}
	return url
}

// Push is the receipt At and Replace return: the command succeeded and the
// session is at a URL.
type Push struct {
	url     string
	replace bool
}

// URL returns the declared address.
func (p Push) URL() string { return p.url }

// Replaces reports whether the client replaces its history entry with the URL.
func (p Push) Replaces() bool { return p.replace }

func (p Push) nextURL() string { return p.url }

type redirect struct{ url string }

func (r redirect) nextURL() string { return r.url }
