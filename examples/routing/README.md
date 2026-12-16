# routing

An experimental, minimal example of one-way body-swap navigation.

Every page is a normal server-rendered templ page served from the same handler
path a full navigation uses. There are no fragment routes or special page
handlers. A small client module in the head (`client/modules/nav.ts`) intercepts
plain same-origin link clicks, fetches the same URL, swaps the body with
Idiomorph, updates history, and sends a small `/_nav/settled` notification after
the swap. Any redirect, non-200 response, or failed swap falls back to a normal
browser navigation.

The layout does not use `Boot` or load the live runtime. The persistent head
holds the global routing module; page-only modules live in the page body. The
`/about` body renders the `about` module script. Full loads execute it as a
normal script; after a body swap, the routing module imports the page modules
declared by the fetched body and calls their exported `init()` hook.

```sh
npm install
npm run generate
go run .
```

Open <http://localhost:8080>, click through the links, and watch the server log
for the `navigation settled` line after each swap. Disable JavaScript or open a
link in a new tab to see the same pages as full server navigations.
