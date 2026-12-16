# routing

An experimental, minimal example of one-way body-swap navigation.

Every page is a normal server-rendered templ page served from the same handler
path a full navigation uses. There are no fragment routes or special page
handlers. Two small deferred modules in the persistent head own the feature:

- `runtime.ts` resolves page descriptors through the generated manifest, imports
  generated page-module entries, and runs their lifecycle hooks.
- `nav.ts` intercepts plain same-origin link clicks, fetches the same URL,
  replaces the body with `innerHTML`, updates history, and sends a small
  `/_nav/settled` notification after page initialization.

The layout does not use `Boot` or load the live runtime. Page modules are
authored in `client/pages/*.ts` and export `init`/optional `destroy` hooks. The
example's build plugin (`internal/pagegen`) wraps each one into a generated
entry (`pages/<name>`) that registers its hooks with the shared registry
(`client/modules/registry.ts`), so the runtime and page entries share one chunk
and one registry instance without a window global.

A page declares its modules with the server component `PageModules(...)`, which
emits a non-executable `application/tc-page` JSON descriptor in the body. Full
loads and body swaps follow the same path: the runtime reads the descriptor,
imports the generated entries, and calls `init` (or `destroy` before a swap).
Any fetch, descriptor, import, or init failure falls back to a normal browser
navigation.

```sh
npm install
npm run generate
go run .
```
