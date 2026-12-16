# Body-swap routing experiment: evaluation and resume notes

Status: experiment complete; evaluation phase. Branch:
`experimental/body-swap-routing`.

This document is the canonical handoff for revisiting the experiment in a
fresh session. `/home/agent/docs/routing-experiment.md` is only this container's
working log and does not survive teardown.

## Fresh session: start here

```sh
cd /workspace/templatic
git branch --show-current        # experimental/body-swap-routing
git log --oneline -12
git status --short
```

The branch keeps the existing examples untouched and adds three experimental
examples. No server survives container teardown; start one as needed.

### `examples/swap-lab` — recommended first look (Idiomorph + smoke flows)

```sh
cd examples/swap-lab
npm install
npm run dev                       # http://localhost:8080
```

Clean lab: persistent `Boot`/live runtime in the head, generated page-module
wrapper/descriptor, **Idiomorph** body morph, validated form, native fallback,
auth/token-param boundary, rendered collection, live-bound hooks island, 404
fallback, static shell boundary.

### `examples/routing` — architecture lab (innerHTML + page modules)

```sh
cd examples/routing
npm install
npm run dev                       # http://localhost:8080
```

Clean architecture lab: generated page-module wrappers/registry, server
`PageModules` descriptor, `innerHTML` body swap, live cells, hooks/lazy island,
validated/command forms with URL push and replay history, static/live boundary.
Uses an app-local `cmd/templatic` CLI with the `internal/pagegen` plugin.

### `examples/app-routing` — duplicated app integration fixture

```sh
cd examples/app-routing
npm install
npm run dev                       # http://localhost:8080; ROUTER=stdlib|chi|echo
```

Copy of `examples/app` with body-swap opt-in; `examples/app` itself is
untouched. Uses `innerHTML`, existing hooks/islands/collections/forms/commands,
session URL sync on settle, auth redirects, and `cmd/pages` static shell.

### Dev-loop and test caveats

- Editing `internal/clientruntime/ts/*` requires restarting `templatic dev`:
  the CLI embeds/copies the runtime on build.
- Do not run `npm run generate` manually while a dev server is building in the
  same example; they race on `.templatic/dist`.
- Browser history is shared per origin across experiments. Use a fresh browser
  context/profile when testing popstate/replay; old replay-pair entries from
  another example can trigger stale commands.
- All examples use `:8080` by default; stop one before starting another.

## Settled experiment contract

- Server is authoritative: same routes, handlers, middleware, auth and status
  codes; successful navigation fetches the full server-rendered document from
  the same URL. No fragment endpoints or client route table.
- Body swap is opt-in and opt-out; plain links remain real links. Any redirect,
  non-200, non-HTML, shell/config mismatch, or swap/init failure falls back to
  normal browser navigation.
- Persistent head shell holds global CSS, `Head`, `Boot` config/live runtime,
  and the swap/page-lifecycle modules. The body is the swapped region.
- Executable JS comes from the bundle/manifest and head runtime (hooks,
  islands, generated page modules); the body carries markup and declarative
  data (`application/tc-props`, `application/tc-page`, hook/cell/region
  markers). No executable body scripts are required by the design.
- Page modules are authored as `client/pages/*.ts` exporting `init(root)`;
  build wraps them into manifest entries that register with a shared registry
  chunk, and a server component emits an `application/tc-page` descriptor.
  Page modules live for the document lifetime; no generic page-module teardown.
- Runtime hooks are templatic-owned and torn down before the body is replaced.
- Live session persists in the document/tab across swaps; after a successful
  swap `/_nav/settled` posts `{path}` with `X-TC-Sid` and the server updates
  `Session.URL`. Used-topic pruning is still open.

## Verified behavior and fixtures

- `examples/routing`: SSE/session continuity across swaps; cell updates after
  swapping to a new topic (`scan` reconciles subscriptions); runtime hook
  `destroyed`/mounted; lazy island load after swap; generated page module init;
  form command URL push + replay-pair history after swap; static/live shell
  boundary full reload.
- `examples/app-routing`: Home→Live swap with hooks/islands; Orders table refresh
  after session URL sync; Lit `order-table` mount; theme root-attr sync; auth
  redirect to `/login` full navigation; `cmd/pages` static swap without settle;
  original `examples/app` unchanged.
- `examples/swap-lab`: Idiomorph header node/focus retention; hooks teardown and
  remount; live-bound hooks-island cell updates; validated form field errors and
  cell update; native invalid POST 422 with `aria-invalid`; auth login/logout;
  chat room swap keeping collection/session; token-param boundary full reload;
  404 fallback.
- Tests: `internal/clientruntime` typecheck, 135 Vitest tests, API report;
  `go test ./live`; per-example `check-ts`, `go vet`, `go build`.

## Required changes / refactoring ideas

### Client runtime (already prototyped on this branch)

1. `boot.ts`: wait for DOM readiness before DOM-dependent phases so `Boot` can
   live in the persistent `<head>` with its `async` script.
2. `index.ts`: `scan(root)` scans hooks, islands, modules and (when the page has
   a live token) updates used-topic subscriptions; exported `teardown(root)`
   destroys hooks before DOM replacement. API report updated.
3. `history.ts`: dispatch cancelable `tc:popstate` with `{state, pair, replay}`
   before default behavior; the swap claims plain entries, swaps the destination
   page first, then calls `replay()` for a replay pair. Unclaimed entries keep
   the existing replay/reload path.
4. Optional later: expose hook morph callbacks so a morphing swap can preserve
   hook state instead of teardown/remount.

### Live package

1. `Session.SetURL(path)` exported to sync session URL from post-swap metadata
   (validates plain same-origin path); used by settle after `X-TC-Sid`.
2. Open: replace/prune `Session.used` and collection subscriptions on
   navigation instead of only growing; decide client-reported vs server-derived
   page topic set.
3. Open: provide a first-class settle/navigation-metadata helper or command
   instead of every app writing `/_nav/settled`.

### Server components / build

1. Head-compatible Boot placement (or a shell component exposing Boot config in
   head); accept that automatic island preloads are lost because the body is
   not rendered yet, or allow explicit head/module preloads (lazy island
   loading was fine in tests).
2. Experimental server descriptor component (`PageModules`/`application/tc-page`).
3. Experimental build plugin generating page-module wrapper entries + shared
   registry (currently app-local in `routing`/`swap-lab` via `cli.With`).
4. Document migration recipe: move Boot into head, import/load nav module, add
   settle endpoint, keep original app untouched until validated.

## Pros / cons / tradeoffs

### Pros

- Persistent SSE/session across navigation: no new EventSource, no per-nav
  session creation/handshake, avoids 30s old-session grace overlap, live
  collections/subscriptions stay warm, one transport per tab (future WebSocket
  friendly).
- Server remains fully authoritative; progressive enhancement with a universal
  full-navigation fallback and simple opt-out.
- Existing templatic primitives keep working: hooks, lazy islands, collections,
  forms/commands, URL pushes + history replay, theme/root attributes.
- Generated page modules + manifest keep page JS build-managed, hashed, lazy,
  CSP-friendly, with no executable body scripts.
- Idiomorph swap preserves unchanged DOM nodes/focus; innerHTML swap is a
  predictable fresh-DOM fallback.

### Cons / costs

- Non-trivial runtime/API surface: Boot head/DOM-ready guard, scan/teardown,
  history claim/replay, session URL sync, token-param guard, settle endpoint.
- Required full-reload boundaries: live↔static shell, token/app-param changes
  (auth identity), redirects/non-200, shell/config mismatch.
- Boot in head loses automatic island preloads (lazy loading accepted).
- Teardown-before-morph resets hook-managed widget state even when Idiomorph
  reuses DOM nodes; preserving hook state needs morph-callback integration.
- Long-lived document/JS heap; server used topics/subscriptions only grow.
- Literal executable body `<script>` tags and unbuilt third-party scripts do
  not rerun after a swap; must opt out/full reload (generic script execution was
  explored and deliberately rejected).
- Scroll restoration, focus management/a11y announcements, bfcache and CSP/SRI
  interactions are not fully solved.
- `_nav/settled` is app-local today; token/session params cannot be changed in
  an existing session (hence auth-param boundary reload).

## Residual risks / untested

- `app-routing` browser-tested only on `stdlib`; `chi`/`echo` compile only.
- Lit-bound island live updates after swap checked via initial mount in
  `app-routing`; live-bound update path verified via hooks-island cell in
  `swap-lab`.
- Scroll restoration, focus policy, screen-reader behavior, CSP/SRI, bfcache
  not deeply tested.
- Static `cmd/pages` tested; multi-tab heavy load/memory profiling not done.

## Recommendation and next decisions

Pursue as an **opt-in experimental feature**: the core mechanism is sound, the
session/SSE continuity benefit is real, and required runtime changes are
bounded. Suggested implementation order:

1. Minimal runtime swap contract (`scan`/`teardown`, history claim/replay,
   Boot head support, session `SetURL` + settle helper) and an experimental
   package/harness; keep full-document fetch and full-navigation fallback.
2. Decide token-param boundary policy (ignore `tc.*`, reload on app params
   change) and document it.
3. Decide topic pruning and settle helper placement.
4. Add generated page-module wrapper/descriptor support as a second phase.
5. Add UX follow-ups: scroll/focus policy, morph hook callbacks if needed.
6. Only then migrate an existing example with the small layout/settle changes.

## Commit index (newest first)

- `4d9f3fd` examples: add clean Idiomorph smoke lab with auth, forms, bound island
- `5137b2f` examples: add app-routing integration fixture and session URL sync
- `7bff67a` examples/routing: add static shell boundary and config check
- `66f7982` examples/routing: add command URL push and swap-aware replay history
- `5ebfe3f` examples/routing: add runtime hook and lazy island to swap lab
- `ce909b5` examples/routing: drop generic page-module destroy; keep runtime hook teardown
- `e6d780e` experimental: wire live runtime in head and page swap scans
- `888e8b5` Revert "examples/bootstrap: opt into experimental body-swap navigation"
- `b3b951d` examples/routing: generate page-module wrappers and swap with innerHTML
- `17481ce` examples/routing: combine deferred runtime scan with body module markers
- `5a5e430` examples/routing: put global scripts in head and page scripts in body
- `010bf8e` examples: add minimal body-swap routing prototype
