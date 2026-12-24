# generate

The templatic build step. `generate.Run` turns `.templc` and plain `.templ` files and the app's
client code into Go glue (`*_tc.go`), generated component modules, a copy of the
browser runtime and an esbuild bundle with a `tc.json` manifest. The `templatic
generate` and `templatic dev` commands (see [`cli`](../cli)) call it.

The package documentation covers what `Run` does step by step, the options and
the plugin API:
<https://pkg.go.dev/github.com/nkapatos/templatic/generate>

Plugins that ship with templatic are in [`plugins/`](../plugins).

## Page entries

Pass a `.templc` page component to `templc.Handler` to give the generator a
root for that page's client bundle. The app still decides where and how to
serve that handler. Calling `Render` directly renders the component but does
not declare a page entry.

The generator includes live wiring for pages that compose components with
live bindings. It also follows component renderers registered on live regions
and collections so new markup can use the same page bundle. `BootOptions.Live`
gives the runtime the app's endpoint; it does not include the runtime on its own.
Import client modules normally from the component script that uses them.

Use a component script's `onMount`, `onUpdate`, and `onUnmount` for behavior
the component owns. For optional DOM hooks, import `defineHook` and `scan`
from `templatic/hooks`, not from `templatic`. Attach a named hook on an element
with `hook:note-title` or pass a Go value with `hook:note-title={ label }`. The
compiler encodes args as JSON. Multiple hooks mount in attribute order and
are destroyed in reverse order. Defining a hook opts the page into hook
updates for live regions and collections; generated pages that do not use
hooks do not load the scanner. See [Baseline's hook example](../examples/baseline/components/hooks.templc).

## Native command forms

A `.templc` form can use `action={ Add.Action("/add") }` with `method="post"`.
Mount `Add.Form` at that URL. The generator wires the typed command without
replacing the form or its controls, so the browser can still submit it natively.
Use `live.RejectedForm` to render rejected values and messages, and
`aria-errormessage` to associate an input with its error message. Return
`live.Redirect` to load a new page after success in either mode, or return
`nil` for an in-place enhanced update. To run local UI behavior after an
enhanced submit succeeds, bind `on:tc-form-success` on the form to a
component script handler.

## GET navigation

Add `navigate:to="results"` to a link or GET form to update the element with
`id="results"`. The same URL and Go handler render the page either way.
The generated client replaces the target's contents and fetches the URL again
on Back and Forward. It uses ordinary document navigation if the destination
does not share the region and its assets. A page using this feature alone
does not load the live channel. On a live page, region navigation keeps the
session and reports the address after the view and history commit. Live DOM
updates wait for that report so stale swaps cannot repaint the new view. If
the report fails, the browser reloads its current address. History never
resubmits a form POST.

## Live attributes

In `.templc`, an attribute expression of type `*live.Cell[T]` renders the
cell's current value on the server and follows later updates. For example,
`<meter value={ tank }></meter>` binds `value` to `tank`. Use
`value={ tank.Get() }` for a snapshot instead. Ordinary Go values keep templ's
attribute semantics, and plain `.templ` files are unchanged.

A live cell can bind `class`, `value`, `data-*` (except `data-tc-*`) or
`aria-*`. This uses the existing live channel, not a component script.

## Component inputs

Use `client:props={ value }` on a top-level element to expose a single Go
struct to the component script. The generator resolves the expression in
the template's Go scope, emits its JSON and generates the type of `props`.
On a redraw, a retained component reads the new value and passes it to
`onUpdate`. Ordinary Go parameters are not serialized, even if named `props`.
Without a projection, lifecycle callbacks receive the element alone.

Use `client:cell:name={ cell }` on a top-level element when script needs to
read or react to a `*live.Cell[T]`. It declares the read-only, typed signal
`name` (`name.value`, `name.subscribe`) separately from the props snapshot.
The server seeds it for first render; live updates take over without resetting
local state on redraw. The topic belongs to the mounted script instance. A
redraw that changes the bound topic starts a new script instance; a redraw of
values alone does not. Use live text or attributes when only the DOM needs the
value, and compose live regions normally. See [Baseline's props example](../examples/baseline/components/props.templc).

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
such as a chart instance. Generated components use Lit for lifecycle and keep
templ's server-rendered light DOM; scripts do not need a second client template.
Apps with scripted components install `lit`. Pages that use no scripted
components do not load it.

A scripted table row can use a single literal `<tr>` root with a direct `<td>`
or `<th>`. The generator puts the lifecycle element inside that cell so the
browser keeps the native row and its cells. Bindings and `root` still refer
to the authored row. Give rows stable HTML IDs when live redraws reorder them
so the existing instances can be retained. See [baseline rows](../examples/baseline/components/rows.templc).

## Files

| File | Holds |
|---|---|
| `doc.go` | the package documentation |
| `generate.go` | `Options`, `Mode`, `Summary` and `Run`; finding template files; removing orphaned generated files |
| `layout.go` | `GenDir` (`.templatic`), the marker file, path checks, dist generations, atomic writes |
| `render_file.go` | template Go emission and style text extraction |
| `directives.go` | lowers template bindings, element refs and events |
| `live_attributes.go`, `form_attributes.go` | lower typed live bindings and command form actions before final Go emission |
| `render_go.go` | lowers typed attributes and emits template Go |
| `render_sources.go` | emits component modules, lifecycle callbacks and page entries |
| `page_handlers.go`, `page_assets.go`, `region_assets.go` | discover page handler roots; resolve dependencies through composition and live regions |
| `gen_go.go` | the `_tc.go` writer: imports and unresolved qualifier check |
| `program.go` | type-checks the module with `go/packages` and collects calls into `live` |
| `commands.go` | writes `.templatic/commands.ts` from `live.NewCommand` calls |
| `props.go` | converts a props struct to TypeScript interfaces, following `encoding/json/v2` rules |
| `relimports.go` | relative import patterns used to rebase component scripts and styles |
| `runtime_copy.go` | copies the client runtime and writes `tsconfig.json` |
| `clientdeps.go` | checks the installed client dependency versions |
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
