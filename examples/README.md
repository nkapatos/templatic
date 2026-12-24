# Examples

Apps built with templatic. Each is its own Go module so the library's module
graph stays free of `lit`, chi, echo, Tailwind and Caddy.

| Example | Shows |
|---|---|
| [`baseline`](baseline) | the minimal site for evaluating generator output and template directives |
| [`app`](app) | the main app: ordinary GET navigation, native typed POST forms, live state and collections, and routing under chi, echo and the standard library |
| [`bootstrap`](bootstrap) | one generated page styled with Bootstrap CSS bundled from npm |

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

In the main app, Orders uses the same GET for search, filters, sorting,
pagination and history. The queue controls and chat forms use ordinary POSTs;
the compiler provides in-place updates, and component scripts handle local
interactions like dragging or returning focus to the message field.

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
