# swap-lab

A clean experiment for body-swap navigation, isolated from the larger app
example. It combines the live runtime in the persistent head, generated page
modules, **Idiomorph** body swapping, and focused smoke flows:

- `/notes`: validated form (`lab.note`) with JS field-error marking and a native
  422 fallback; a valid value updates a live cell.
- `/login`, `/chat`, `/chat/other`: native login/logout, admitted pages with a
  page-token `user` param, and a server-rendered `lab.messages` collection with
  a post form. Swapping between chat rooms keeps the session; crossing between
  the authenticated and unauthenticated shells falls back to full navigation
  because the page-token params differ.
- `/about`: a hooks island (`swap-greeting`) that subscribes to the live
  `lab.chip` cell through its island context and disposes on unmount, plus a
  generated page module (`about`).
- `/broken`: a 404 page used to verify non-200 fallback to full navigation.
- `/plain`, `/plain/next`: static shell boundary (no live token/SSE) kept from
  the routing lab.

The persistent head contains `Head`, `Boot` config/live runtime, and the
deferred `runtime`/`nav` modules. `nav.ts` tears down old hooks, morphs the body
with Idiomorph, scans the new DOM, reconciles live subscriptions, coordinates
`tc:popstate` replay pairs, and posts `/_nav/settled` with `X-TC-Sid` so the
server session URL follows the swap.
