# Examples

Apps built with templatic. Each is its own Go module so the library's module
graph stays free of `lit`, chi, echo, Tailwind and Caddy.

| Example | Shows |
|---|---|
| [`app`](app) | the main one: routing under chi, echo and the standard library, live state, forms, commands, islands, a production setup |
| [`app-routing`](app-routing) | experimental copy of `app` with body-swap navigation opted in |
| [`swap-lab`](swap-lab) | clean experiment: Idiomorph swap, auth/collection, validated form, live-bound island |
| [`bootstrap`](bootstrap) | Bootstrap from npm, with its tooltip and modal hooks |
| [`templui`](templui) | the copied component set |
| [`routing`](routing) | experimental: one-way body-swap navigation over normal server pages |

Run one from its own directory. `mise` is optional; the `npm run` scripts
below are what it wraps:

```sh
cd examples/app
npm install
npm run dev        # generate, watch and serve
```

`mise run dev` and `mise run check` do the same. `check` — `npm run check-ts`
plus `go vet ./...` — needs a prior `npm run generate`.

## Copying an example into your own project

Every example has

```
replace github.com/nkapatos/templatic => ../..
```

which only resolves inside this repository, and the `require` line above it names
no real release. Drop both the `replace` and the placeholder `require`, then let
Go pick the version:

```sh
go mod edit -dropreplace=github.com/nkapatos/templatic -droprequire=github.com/nkapatos/templatic
go get github.com/nkapatos/templatic@latest
go mod tidy
```
