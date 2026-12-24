# baseline

The minimal functional site used to exercise and evaluate templatic's
generator: multiple pages with distinct per-page assets, a shared component,
server-rendered props, and declarative templatic bindings in
`.templc` components compiled into generated client code.

```sh
npm install
npm run generate
go run .
```

Open <http://localhost:8080/>, /about, /settings, /browse, /live-browse, /live,
/rows, /hooks, /props and /static.

On `/browse`, links and the search form use the same GET with and without
JavaScript. With JavaScript, the results update in place and the disclosure
stays open through Back and Forward. No live connection is opened.

On `/live-browse`, the result refreshes over SSE once a second. Follow either
link, then go Back or Forward: later live refreshes keep showing the selection
in the address bar, without opening another connection.

On `/live`, submit an amount of `0` to see the same field error with and
without JavaScript. A valid amount changes the shared total. The feed also
receives new rows over the live channel; each row's Mark button updates only
that row.

On `/rows`, mark both table rows, then redraw. The retained row moves, updates
its label, and keeps its marks; the new row starts at zero. The table keeps
its native rows and cells throughout.

On `/hooks`, a named hook sets the note’s title from a Go argument. Redraw it:
the same note element gets the new title. The other routes do not load the
hook scanner.

On `/props`, mark the panel, then advance its pulse or redraw it. The pulse is
read by script through `client:cell:pulse`; only a redraw updates the projected
revision. Both preserve local marks. Toggle the panel off, advance the pulse,
and toggle it on: a new instance starts with the current pulse and no marks.
The nested live region stays server-rendered, outside both client inputs.
