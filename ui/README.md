# ui

The templ components and attribute builders that bind server-rendered markup
to a `live.World`. They emit `data-tc-*` markers that the client runtime
(started by `templatic.Boot`) reads to update elements, raise commands and post forms.

API documentation: https://pkg.go.dev/github.com/nkapatos/templatic/ui

## Neighbours

- `live` declares the cells, regions, collections and commands these components
  take as arguments.
- The root package provides `Head` and `Boot`, which load the client runtime
  that these markers depend on.
- Used from `.templ` files, for example `@ui.Cell(count)`.

## Files

| File | Holds |
| --- | --- |
| `cell.go` | `Cell`, `CellAttr`, `Bind`, `BindAttr`, deprecated `SessionCell` and `SessionCellAttr` |
| `region.go` | `Region` |
| `action.go` | `Button`, `Link`, `Swaps`, deprecated `Action` and `ActionLink` |
| `form.go` | `FormFor`, `Multipart`, `ClearOnSuccess`, `ResetOnSuccess`, `FocusOnSuccess`, `Hidden`, `Failed`, `Refused`, `FieldError`, `FormError`, `FieldValue`, `FieldValues`, deprecated `Form` |
| `hook.go` | `Hook`, `Hooks`, `HookSpec` |
| `island.go` | `Island` |
| `module.go` | `Module` |
| `option.go` | `Option`, `PostTo`, `Class`, `Attrs` and the shared element configuration |
| `doc.go` | the package documentation |

## Tests

```sh
go test -race ./ui/...
```

Tests render components and check the markup. `mise run test` runs the whole
module.
