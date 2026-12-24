# clientruntime

The TypeScript source of templatic's browser runtime: live-channel handling,
commands, forms and opt-in hooks. It is a private npm project
(`@templatic/clientruntime`) inside the Go module. [clientruntime.go](clientruntime.go)
embeds `ts/*.ts` and `package.json`. `templatic generate` copies the sources into an
app's `.templatic/runtime`, and the app's bundle includes them. The Go API is on
[pkg.go.dev](https://pkg.go.dev/github.com/nkapatos/templatic/internal/clientruntime).

## ts/ modules

| File | Holds |
| --- | --- |
| `tc.ts` | Shared state: page config, live status, `tcState`, ready state, event bus, cells. |
| `connect.ts` | The live-channel EventSource with manual reconnect. |
| `collections.ts` | Applies collection ops and reset to server-rendered collections. |
| `topic-demand.ts` | Current demand from collections, markup, page code, and mounted component bindings; independent of the connection. |
| `subscribe.ts` | SSE/HTTP topic reconciliation and catch-up. |
| `uses.ts` | Discovers topics from live markup and page-level cell reads. |
| `live.ts` | Applies wire events: cell, swap, collection ops/reset; morphing; cell attributes. |
| `commands.ts` | Sends commands and form posts; `CommandError`; history replay receipts. |
| `navigation.ts`, `live-navigation.ts` | GET region navigation, history, and session address updates when live. |
| `forms.ts` | Form submission and error marking. |
| `history.ts` | The popstate handler that replays pushed entries. |
| `nav.ts` | Runs one navigation (link click, history replay) at a time; the newest waiting wins. |
| `hooks.ts` | `defineHook` and the opt-in hook lifecycle. |
| `markup.ts` | Live morph callbacks: focused fields, generated component refresh, and optional markup observation. |
| `legacy-app.ts` | Loads `app` for pages without a generated entry. |
| `context.ts` | `ComponentContext`: the scoped context hooks receive. |
| `component-element.ts` | Lit lifecycle for generated scripts on server-rendered markup. |
| `components.ts`, `props.ts` | Bindings, local signals and server-rendered props. |
| `component-cells.ts` | Versioned seeds and live signals for declared component cell inputs. |
| `dev.ts` | Dev frames: reload, CSS swap, build-error overlay. |
| `index.ts` | The public runtime API (`cell`, `on`, `send`, ...), imported from `templatic`. |
| `hooks-api.ts` | The opt-in `templatic/hooks` API (`defineHook`, `scan`, and hook types). |
| `assets.d.ts`, `css.d.ts` | Type declarations for asset and CSS imports. |

## Develop

Run from this directory (needs the node version pinned in the root `mise.toml`):

    npm ci
    npm run typecheck   # tsc over ts/ and test/
    npm test            # Vitest with happy-dom

Tests are `test/<module>.test.ts`; shared fakes (config, EventSource, fetch,
animation frames, morph recording) and the per-test cleanup are in `test/support/`.

The public API is checked with API Extractor against
[etc/clientruntime.api.md](etc/clientruntime.api.md) and [etc/hooks.api.md](etc/hooks.api.md):

    npm run api          # fails if the exported API differs from the report
    npm run api:update   # rewrites the report; commit it with the intended change

## mise tasks

Run from the repo root. Each depends on `npm-install`, which runs `npm ci` once
if `node_modules` is missing.

| Task | Runs |
| --- | --- |
| `mise run typecheck` | `npm run typecheck` |
| `mise run test-ts` | `npm test` |
| `mise run api` | `npm run api` |

`mise run check` runs all three, along with the Go checks.
