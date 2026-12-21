# ui

The templ components and attribute builders that bind server-rendered markup
to a `live.World`. They emit `data-tc-*` markers that the client runtime
(started by `templatic.Boot`) reads to update elements, raise commands and post forms.

API documentation: https://pkg.go.dev/github.com/nkapatos/templatic/ui

## Neighbours

- `live` owns commands and renders cells, regions and collections directly.
- The root package provides `Head` and `Boot`, which load the client runtime
  that these markers depend on.
- Use `@ui.FormFor(Add, ui.PostTo("/add"))` for a typed form and `@count` for the live cell itself.

## Files

| File | Holds |
| --- | --- |
| `region.go` | `Region` |
| `action.go` | `Button`, `Link`, `Swaps`, deprecated `Action` and `ActionLink` |
| `form.go` | `FormFor`, `Multipart`, `ClearOnSuccess`, `ResetOnSuccess`, `FocusOnSuccess`, `Hidden`, `Failed`, `Refused`, `FieldError`, `FormError`, `FieldValue`, `FieldValues`, deprecated `Form` |
| `hook.go` | `Hook`, `Hooks`, `HookSpec` |
| `module.go` | `Module` |
| `option.go` | `Option`, `PostTo`, `Class`, `Attrs` and the shared element configuration |
| `doc.go` | the package documentation |

## Tests

```sh
go test -race ./ui/...
```

Tests render components and check the markup. `mise run test` runs the whole
module.
