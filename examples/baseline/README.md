# baseline

The minimal functional site used to exercise and evaluate templatic's
generator: multiple pages with distinct per-page assets, a shared component,
server-rendered props, and declarative `bind:*`/`on:*` directives in
`.templc` components compiled into generated client code. It mixes plain
`.templ` components/pages with `.templc` pages that are interactive or purely
static. No pragmas and no hand-written client files.

```sh
npm install
npm run generate
go run .
```

Open <http://localhost:8080/>, /about, /settings and /static.
