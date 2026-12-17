# baseline

The minimal functional site used to exercise and evaluate templatic's
generator: multiple pages with distinct per-page assets, a shared component,
server-rendered props, and declarative `bind:*`/`on:*` directives in
`.templc` components compiled into generated client code. No pragmas and no hand-written client files.

```sh
npm install
npm run generate
go run .
```

Open <http://localhost:8080/> and <http://localhost:8080/settings>.
