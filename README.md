# templatic

[![Go Reference](https://pkg.go.dev/badge/github.com/nkapatos/templatic.svg)](https://pkg.go.dev/github.com/nkapatos/templatic)
[![check](https://github.com/nkapatos/templatic/actions/workflows/check.yml/badge.svg)](https://github.com/nkapatos/templatic/actions/workflows/check.yml)

templatic is a Go library built on [templ](https://templ.guide) that extends it for server-rendered pages that stay up to date on their own. Fragments, Go logic, scripts and styles live together in the template file; the generator produces the Go, the client (Lit and idiomorph) and the bundle. When server state changes, every open page updates in place — without a reload and without writing a JavaScript app.

It is not a server or app framework, and not a front-end framework: your program owns the server and routes; templatic hands you `net/http` handlers and middleware to plug in.

[DOGMA.md](DOGMA.md) is the goal and acceptance standard for templatic. Read it before designing or changing anything.

> templatic is in early development. APIs may change before the first release.

## Quick start

You need [Go](https://go.dev/dl/) 1.27.5 or newer and [Node.js](https://nodejs.org/) with npm.

```sh
go install github.com/nkapatos/templatic/cmd/templatic@latest
templatic init myapp
cd myapp
go mod tidy
npm install
go tool templatic generate
go run .
```

Open <http://localhost:8080> — the starter app is a counter. Open it in two browser windows, add to the count in one, and watch the other update.

While you work, `npm run dev` rebuilds when you save, restarts the server when Go code changes, and reloads open pages.

## Where to go next

- [DOGMA.md](DOGMA.md) — the goal and acceptance standard; this file wins
- [examples/](examples) — apps built with templatic; start with [`examples/app`](examples/app)
- [design.md](design.md) — architecture, rules, decisions
- [CONTRIBUTING.md](CONTRIBUTING.md) — for contributors
- [experimental/](experimental) — an optional file-based pages router

## Acknowledgements

templatic builds on, and borrows ideas from, these projects:

- [templ](https://templ.guide): the template language and compiler templatic extends.
- [Phoenix LiveView](https://github.com/phoenixframework/phoenix_live_view): server-held state that drives the page, and server-declared URLs on updates.
- [Hotwire Turbo](https://turbo.hotwired.dev): plain page loads as the fallback that always works.
- [Astro](https://astro.build): islands, client code only where a page needs it.
- [htmx](https://htmx.org) and [Livewire](https://livewire.laravel.com): hypermedia-driven pages, and lessons on browser history.
- [idiomorph](https://github.com/bigskysoftware/idiomorph), [Lit](https://lit.dev) and [esbuild](https://esbuild.github.io): the libraries templatic uses in the browser and in the build.

## License

MIT.

