# routing

An experimental, minimal reference for one-way body-swap navigation.

Every page is a normal server-rendered templ page served from the same handler
path a full navigation uses. There are no fragment routes or special page
handlers. The persistent head is the document shell: it holds templatic's
`Head`/`Boot` config and live runtime, plus two deferred experiment modules:

- `runtime.ts` resolves page descriptors through the generated manifest, imports
  generated page-module entries, and runs their lifecycle hooks.
- `nav.ts` intercepts plain same-origin link clicks, fetches the same URL,
  replaces the body with `innerHTML`, updates history, scans the new DOM, and
  sends a small `/_nav/settled` notification after page initialization.

The example has a real `live.World` and SSE connection. Home shows the
`routing.home` cell and About shows `routing.about`; both tick on the server once
a second. After a swap, `nav` calls `teardown(oldBody)` before replacing the DOM
and `scan(newBody)` afterward, which mounts hooks/islands/modules and subscribes
the session to the new page's live topics. The runtime's `tc:popstate` event
lets the swap claim plain history entries while replay-pair entries stay with the
runtime.

Page modules are authored in `client/pages/*.ts` and export an `init(root)`
hook. The example's build plugin (`internal/pagegen`) wraps each one into a
generated entry (`pages/<name>`) that registers its hook with the shared
registry (`client/shared/registry.ts`), so the runtime and page entries share
one chunk and one registry instance without a window global.

A page declares its modules with the server component `PageModules(...)`, which
emits a non-executable `application/tc-page` JSON descriptor in the body. Full
loads and body swaps follow the same path: the runtime reads the descriptor,
imports the generated entries, and calls `init`. Page modules live for the
lifetime of the document; no generic module teardown is attempted on a body
swap. Home also has a form for a live command (`routing.bump`) that updates the home
cell and returns a `live.At` URL. History entries carrying a runtime replay pair
are claimed by the swap too: on popstate it swaps to the entry URL first, then
calls the replay callback from the `tc:popstate` event to restore the command
intent and any URL it returns. Any fetch, descriptor, import, or init failure
falls back to a normal browser navigation.

`/plain` and `/plain/next` use `StaticLayout`: Boot loads the runtime and hooks
without a live token, so a full load opens no SSE connection, while swaps
between plain pages still work in the same document. Crossing between the live
and static shells falls back to a full navigation because the persistent Boot
config/token belongs to the document; the swap compares the non-secret Boot
config fields (including token presence) before replacing the body.

```sh
npm install
npm run generate
go run .
```
