# generate

The templatic build step. `generate.Run` turns `.templc` and plain `.templ` files and the app's
client code into Go glue (`*_tc.go`), generated component modules, a copy of the
browser runtime and an esbuild bundle with a `tc.json` manifest. The `templatic
generate` and `templatic dev` commands (see [`cli`](../cli)) call it.

The package documentation covers what `Run` does step by step, the options and
the plugin API:
<https://pkg.go.dev/github.com/nkapatos/templatic/generate>

Plugins that ship with templatic are in [`plugins/`](../plugins).

## Live attributes

In `.templc`, an attribute expression of type `*live.Cell[T]` renders the
cell's current value on the server and follows later updates. For example,
`<meter value={ tank }></meter>` binds `value` to `tank`. Use
`value={ tank.Get() }` for a snapshot instead. Ordinary Go values keep templ's
attribute semantics, and plain `.templ` files are unchanged.

A live cell can bind `class`, `value`, `data-*` (except `data-tc-*`) or
`aria-*`. This uses the existing live channel, not a component script.

## Component bindings

`bind:text` and `bind:show` accept a signal or a synchronous getter, such as
`const changed = () => count.value !== start`. The getter runs on mount, on a
server redraw, and when a signal it read changes. Keep getters free of side
effects. `bind:value` writes back to its signal and cannot take a getter.

In a `.templc` component, `<canvas bind:this="plot"></canvas>` exposes
`refs.plot` to the script as a read-only `HTMLCanvasElement | null`. The tag
sets the type. Use a unique name per declaration.

Inside a Go `for` loop the same declaration produces a read-only array in
render order, empty when there are no rows. Each row receives its own event
listeners. A bound signal or getter is shared by the rows; put row-local
state in a child component. Go still owns list rendering. See the
[baseline counter](../examples/baseline/components/counter.templc).

Read `refs.plot` when you need the current element. A conditional can leave it
absent, and a server redraw can replace it. `onUpdate` runs after the retained
component's props and bindings refresh. Use `onUnmount` to release resources
such as a chart instance.

## Files

| File | Holds |
|---|---|
| `doc.go` | the package documentation |
| `generate.go` | `Options`, `Mode`, `Summary` and `Run`; finding template files; removing orphaned generated files |
| `layout.go` | `GenDir` (`.templatic`), the marker file, path checks, dist generations, atomic writes |
| `render_file.go` | template Go emission and style text extraction |
| `directives.go` | lowers template bindings, element refs and events |
| `live_attributes.go` | resolves and lowers typed live attribute expressions before final Go emission |
| `render_sources.go` | emits component modules, lifecycle callbacks and page entries |
| `page_assets.go`, `region_assets.go` | resolve page dependencies through composition and live regions |
| `gen_go.go` | the `_tc.go` writer: imports and unresolved qualifier check |
| `program.go` | type-checks the module with `go/packages` and collects calls into `live` |
| `commands.go` | writes `.templatic/commands.ts` from `live.NewCommand` calls |
| `props.go` | converts a props struct to TypeScript interfaces, following `encoding/json/v2` rules |
| `relimports.go` | relative import patterns used to rebase component scripts and styles |
| `runtime_copy.go` | copies the client runtime and writes `tsconfig.json` |
| `clientdeps.go` | checks the installed `idiomorph` version before bundling |
| `bundle.go` | the esbuild build, content hashing, `tc.json`, pruning old files |
| `assetplugin.go` | built-in esbuild plugin for `?url`, `?raw` and `?inline` imports and the default asset loaders |
| `plugin.go` | `Plugin`, `Builder`, the hooks, `Entries`, `Manifest`, `Result` |

## Tests

```sh
go test ./generate
```

The tests run the real pass, including esbuild, so the package takes about 15
seconds. They work on copies of the fixture app in `testdata/app` (a small
module with `node_modules` stubs) and compare against files in
`testdata/golden`. The `mise run test` task runs the whole repo with `-race`.
