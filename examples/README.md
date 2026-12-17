# Examples

Apps built with templatic. Each is its own Go module so the library's module
graph stays free of `lit`, chi, echo, Tailwind and Caddy.

| Example | Shows |
|---|---|
| [`baseline`](baseline) | the minimal site for evaluating generator output and template directives |
| [`app`](app) | the main one: routing under chi, echo and the standard library, live state, forms, commands, islands, a production setup |
| [`bootstrap`](bootstrap) | Bootstrap from npm, with its tooltip and modal hooks |
| [`templui`](templui) | the copied component set |

Run one from its own directory:

```sh
cd examples/app
npm install
npm run dev        # generate, watch and serve
```

`npm run check` typechecks the client and runs `go vet ./...`; it needs a
prior `npm run generate`. Generated Go (`*_templ.go`, `*_tc.go`),
`.templatic/` and built assets are not committed; the generate step writes
them.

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
