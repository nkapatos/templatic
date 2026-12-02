# Examples

Apps built with templatic. Each is its own Go module so the library's module
graph stays free of `lit`, chi, echo, Tailwind and Caddy.

| Example | Shows |
|---|---|
| [`app`](app) | the main one: routing under chi, echo and the standard library, live state, forms, commands, islands, a production setup |
| [`bootstrap`](bootstrap) | Bootstrap from npm, with its tooltip and modal hooks |
| [`templui`](templui) | the copied component set |

Run one from its own directory:

```sh
cd examples/app
mise run dev      # generate, watch and serve
mise run check    # typecheck the client and vet the server
```

## Copying an example into your own project

Every example has

```
replace github.com/nkapatos/templatic => ../..
```

which only resolves inside this repository, and the `require` line above it names
no real release. Delete the `replace` and let Go pick the version:

```sh
go mod edit -dropreplace=github.com/nkapatos/templatic
go get github.com/nkapatos/templatic@latest
go mod tidy
```
