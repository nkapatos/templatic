# templatic design

What templatic is, the rules it keeps, how its parts fit together, and why
it is shaped this way. How to use each package is in its package
documentation.

[DOGMA.md](DOGMA.md) is the goal and the acceptance standard. Where this
document or the code disagrees with it, DOGMA.md wins.

## What it is

A Go library that extends [templ](https://templ.guide) for server-rendered
pages that stay live.

- **templ is the foundation.** templatic builds on templ's parser, AST,
  component model and generator; it does not fork templ, sit beside it or
  merely post-process its output.
- **The template file is the unit.** Fragments, markup, Go logic, scripts and
  styles live together in the templatic template file. The generator turns
  that one source into Go, client code, styles and the bundle.
- **templatic generates the client side.** Its runtime and bootstrap bundle
  Lit and idiomorph because the generator produces their use: components, live
  updates, scripts and styles. Developers do not hand-author that plumbing.
- **Hooks are optional.** Hooks and developer-owned client code are additional
  developer-experience tooling on top of the core, never a substitute for
  generation and never the definition of templatic.
- **No cross-framework linkage.** templatic does not exist to emit attributes
  for external JavaScript frameworks such as HTMX; it generates the client
  behavior itself.
- **State lives on the server.** Values, server-rendered fragments and keyed
  lists are pushed to every open page that shows them; user actions come back
  as commands with typed, validated input.
- **Go declarations are the contract.** Client snapshots, script-bound cells,
  and command input get client types from their Go types. Plain component
  parameters stay on the server unless explicitly projected or bound.

## The building blocks

| Name | What it is | Example |
|---|---|---|
| **Cell** | one live value; every page showing it updates when it changes | a visitor count |
| **Region** | a piece of HTML the server redraws and sends whole | a cart summary |
| **Collection** | a keyed, ordered list the server holds; changes carry an item's HTML or JSON | a chat or activity feed |
| **Command** | an action from the page, with typed, validated input | "add 3 to the count" |
| **Island** | a client component for the parts that need browser code | a chart |

## Rules

1. **A library, not a server or a framework.** Everything templatic exposes
   is an `http.Handler`, a standard `func(http.Handler) http.Handler`
   middleware, a templ component or a function. The app owns `main`, the
   server, the router, the middleware order and its package layout.
2. **Standard `net/http`.** No integration with a specific router, CSS tool
   or build tool. A dependency of the library needs a reason that holds for
   every app that imports it.
3. **HTTP policy is the app's.** Compression, page caching and the app's own
   static files belong to the app or its proxy. templatic sets headers only
   on what it serves itself: the client bundle and the live channel.
4. **The generator reads the app; it does not shape it.** No required
   directory layout, package names or registration. Every binding it
   generates is a call to a public API the app could write by hand.
5. **Generated files are never edited, and the app's files are never
   overwritten.** Generated Go sits beside its `.templ` file and is committed,
   as with templ. Everything else templatic generates lives in one directory
   it owns, which is not committed and is safe to delete. A starter file
   templatic creates for the app is the app's from then on.
6. **The client runtime is templatic's.** It ships inside the Go module and
   moves together with the server side of the wire protocol. Optional
   developer-owned client code stays independent of it and never replaces
   generated client output.
7. **Every public package has a reason to be public:** an app imports it or
   extends templatic through it. Everything else is internal.

## Architecture

```
build    templatic template (fragments, Go, scripts, styles)
           └─ templatic generate, on templ's extended parser and AST
                ├─ Go output and declarations
                ├─ generated client (Lit, idiomorph) from the same source
                ├─ generated styles
                └─ bundler + plugins ─► client bundle + manifest

serve    app's mux, wrapped in templatic's middleware
           ├─ the app's pages, rendered with templ
           ├─ the live channel: an event stream down, commands up
           └─ the client bundle

browser  templatic runtime ◄── events: values, fragments, collection ops
                           ──► commands
```

The build is one step the app runs before it compiles; plugins hook into
it. At run time the app mounts templatic's handlers on its own mux; nothing
runs that the app did not mount.

## The live channel

Server-Sent Events carry state down; commands go up as POST requests. The
contracts apps rely on:

- **Identity is server-minted.** A page carries a signed token that ties it
  to its session; the client never chooses its own identity.
- **Reconnects restore state, not history.** A session that drops its
  connection keeps its place for a grace period; on reconnect it gets the
  current values and fragments, not a replay of every event. A client that
  cannot be caught up reloads.
- **Values are latest-wins.** A burst of changes to one value sends the last
  one. Values are published whole; incremental changes to a dataset are a
  keyed list, not a value.
- **Reach is explicit.** Session state reaches one session; world state
  reaches every session. Either reaches only a page that uses it: its
  markup shows it, a mounted component binds it, or app code deliberately
  reads it for the page. A generated binding holds its topic only for the
  lifetime of its script instance. Demand survives one consumer's removal
  only if another still holds it. Reconnect starts from current demand.
- **Snapshots and signals are independent.** A projected Go struct is plain
  JSON, refreshed by SSR. A script-bound cell has its own versioned seed and
  latest-wins updates. Redrawing props cannot rewind the cell or remount the
  script; changing the bound topic starts a new script instance.
- **Topic demand is independent of transport.** The current SSE/HTTP adapter
  sends held topics on connect and changes as subscribe/unsubscribe commands.
  A future WebSocket adapter can use the same demand and ordered cell values;
  it does not change authoring, component lifecycle, or reach.
- **Islands are units.** A server fragment that contains an island never
  morphs into the island's live DOM; the island remounts.
- **Forms are enhanced first and run once on success.** The runtime
  enhances a form, and when it has an action URL the same form posts natively
  there if JavaScript is unavailable or fails; one command declaration and
  handler serves both. A repeat of a successful submission gets the first
  run's outcome without running the handler again; a failed submission
  releases its id, so a retry runs again.

## Decisions

- **The runtime is embedded and bundled by the app**, as in Phoenix. The app
  bundles templatic's runtime with its islands and its own client code from
  its one `package.json`: one bundle, one runtime instance, one copy of each
  shared library, always matching the server's version. A prebuilt runtime
  served separately would make templatic carry its client libraries itself
  and split the runtime from the islands.
- **The runtime's client libraries are the app's npm dependencies.**
  templatic declares the range it supports, `init` writes the version it was
  tested with, and the build stops with the install command when an
  installed version is out of range.
- **Navigation uses the ordinary GET.** Links and GET forms keep their URL.
  Declared in-place navigation fetches that URL and updates the named region
  without an app-owned navigation command or alternate rendering path.
- **No helpers that templ or the app already have.** Pages render with
  templ's own handler. There is no compression or cache-header middleware:
  that is the app's HTTP policy (rule 3). The live stream flushes every batch
  of frames as it writes it and opts out of proxy buffering, so the app's own
  compression does not hold it back.
- **Keyed lists are collections the world holds, sent as versioned
  deltas.** A collection keeps a keyed, ordered working set in memory, as a
  cell keeps a value, and publishes each upsert and removal once, as an op
  with the next version; a limit bounds it on the server and in the page. A
  collection is either rendered by the server (its ops carry an item's HTML
  and apply to its container) or data for islands (its ops carry JSON and a
  bound field gets the items). A page
  subscribes to the collections its markup shows, with the version it
  rendered, when its stream connects and when a swap brings one in, and
  unsubscribes when its markup no longer shows them. The
  server answers with the ops since that version from a bounded history, or
  with the whole set once the history no longer reaches back. So a
  collection reaches only the pages that show it, and a page is not sent a
  dataset it already holds. This follows Phoenix LiveView's streams, but the
  set is kept once per world rather than per connection, so a page can be
  caught up.
- **The app decides who stays connected; templatic keeps the sessions.**
  `WithAdmit`, `World.EndSessions` and `WithMaxSessionAge` end sessions. A
  page token's TTL bounds render to first connect. A connected page gets a
  fresh token at each attach and every half TTL; a reattach takes only the
  newest or previous unexpired token, a reissued token never creates a
  session, and a page token creates its session once. So a token seen in a
  URL (EventSource cannot send headers) soon stops working, and an ended
  session cannot be recreated from it. The token is not kept in a cookie
  (tabs share it, sessions are per page, and templatic sets no headers on
  the app's pages, rule 3) or in localStorage (open to any script, outlives
  the page). An ended page gets a resync with the reason and reloads through
  the app's own handler, unless it handles the end itself (`onSessionEnd`);
  a refusal does not reload, because reconnecting would be refused again.
- **The generator reads Go through the type checker:** real types across
  packages, aliases, embedded fields, constants and build tags. When
  lowering depends on a type, such as a live attribute expression, the
  generator checks a temporary Go overlay in the expression's real scope
  before emitting the final template Go.
- **JSON follows `encoding/json/v2`** on both sides of the wire. Empty
  collections are empty, not null, so the generated types are true; input
  is strict. A Go type that cannot cross the wire fails the build rather
  than the request.
- **One CLI entry point.** The `cli` package runs every subcommand, and an
  app that wants plugins builds its own binary around it with its plugins.
  Plugins come in only that way, never through flags. The CLI's argument
  library stays behind `cli`'s API, so it can change without an API change.

## Packages

| Package | Role |
|---|---|
| `templatic` | handlers and middleware, asset manifest, `Head`, `Boot` |
| `live` | server state: cells, regions, collections, commands, sessions |
| `live/livetest` | test helpers |
| `generate` | the build step and the plugin API |
| `plugins/*` | first-party plugins: `budget`, `env`, `sri` |
| `cli` | the command line: `generate`, `dev`, `init`, `check-ts`, `clean` |
| `cmd/templatic` | the `templatic` binary |
| `experimental/pages`, `experimental/routes` | optional pages router |

