# app-routing

Experimental copy of [`../app`](../app) with the body-swap navigation opt-in
enabled. The original `examples/app` is unchanged.

Changes from `examples/app`:

- `internal/page/layout.templ` moves `Boot` into the persistent `<head>` shell
  (with the core runtime's DOM-ready guard), so the live config/runtime stay
  outside the swapped body.
- `client/nav.ts` is imported by `client/app.ts` and owns the body swap:
  `teardown(oldBody)` before replacing, `scan(newBody)` afterwards, history
  replay coordination via `tc:popstate`, and a post-swap `/_nav/settled`
  notification.
- `internal/app/nav.go` handles `/_nav/settled`, validates the path, and updates
  the live session URL through `live.Session.SetURL` from the `X-TC-Sid` header.
- `client/nav.ts` skips the notification when the page has no live session
  (`state().sid` empty), so `cmd/pages` static pages do not hit a missing route.
- Root attributes (`html lang`, `data-theme`) are synced from the fetched page.
- Links that trigger hooks/actions (`data-tc-hook`, `data-tc-action`) are left
  to their handlers; normal navigation falls back to full reload on redirects,
  non-200 responses, or live/static shell mismatch.

This is an experiment fixture, not a replacement for `examples/app`.
