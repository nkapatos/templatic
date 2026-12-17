# templatic: notes for contributors and coding agents

templatic is a Go library on templ: server-rendered pages kept live over SSE,
typed commands, islands, and a `generate` build step. Start with
[README.md](README.md), then [DOGMA.md](DOGMA.md) (the goal and acceptance
standard; it wins over every other document and over the code) and
[design.md](design.md) (rules, architecture, the live channel, decisions);
each package directory has its own README (file map, tests) and its package
doc (`go doc ./<pkg>`). Open work is in the GitHub
issues; `alpha` marks what the first release (v0.1.0) needs.

## Commands

```sh
mise install        # pinned go, node and tools (mise.toml)
mise run check      # every check; must pass on a clean tree before a commit
mise run test       # go test -race -shuffle=on ./...
mise run fmt-fix    # gofmt -w .
```

`check` runs: build, fmt, tidy, vet, lint (staticcheck, exhaustive),
lint-actions (actionlint), vuln (govulncheck, needs network), the Go tests,
and for the TypeScript runtime in `internal/clientruntime`: typecheck, Vitest
and the API Extractor report. It ends by asserting the tree is clean, so
commit first, then run it. CI runs the same `mise run check`.

## Conventions

- **Library, not framework.** Apps own `main`, the server, the router and the
  middleware order; templatic hands them `net/http` handlers and middleware.
  Runtime code uses the standard library (`net/http`, `encoding/json/v2`); a
  new dependency needs a reason that holds for every app that imports it.
- **Public packages have a reason to be public** (an app imports them or
  extends through them); everything else goes under `internal/`. Moving or
  renaming packages is a design decision: propose it, do not just do it.
- **Dev tools are pinned in mise.toml**, not in go.mod, so they stay out of
  apps' module graphs. (staticcheck, exhaustive and templ are in go.mod's
  tool block.)
- **Tests** check behavior through the public API, with the standard
  `testing` package (no assertion libraries). Shared fixture code for tests
  lives in `internal/testapp`.
- **Comments:** an exported identifier gets one line stating its contract;
  unexported code gets a comment only for a non-obvious why. Package docs
  (doc.go) carry the overview pkg.go.dev shows. A comment describes the code
  as it is now: not what it replaced, not which PR, issue or bug prompted it,
  and not a restatement of the signature or the identifier's name. Short beats
  complete; a comment that needs a paragraph belongs in the design document.
  Fix a wrong comment when you see it, and delete a stale one rather than
  correcting it.
- **Examples are apps, not library code.** Each example is its own app with its
  own `package.json` scripts and `check` script (typecheck plus `go vet`); the
  library never imports them, and they carry no Go unit tests.
- **Tooling split:** `mise.toml` is for this repository's contributors and CI
  only. Consumer scaffolding and examples use `go tool templatic` and app-owned
  `package.json` scripts; do not assume consumers have mise.
- **Imports:** standard library in one group, then other modules.
- **TypeScript runtime API:** an intended change to `internal/clientruntime`'s
  exports updates the report with `npm run api:update` and commits it with
  the change.
- **Generated files:** in this repository, `*_templ.go`, `*_tc.go` and
  `.templatic/` are never committed: test fixtures generate them during tests
  and examples generate them before building. Apps still choose whether to
  commit the generated Go beside their `.templ` files (design.md rule 5).

## Agent skills

Go skills for coding agents are vendored in [.claude/skills](.claude/skills)
(from samber/cc-skills-golang, MIT). Where a skill and this file disagree,
this file wins: for example no testify, no DI frameworks, no samber libraries.

## Releases

- Changes land on `main` through pull requests. A PR's title is its line in
  the release notes; label it `breaking` when it breaks the public API.
- Versions are semver git tags, `vMAJOR.MINOR.PATCH`, with no pre-release
  suffix. Under v0 a minor release may break the API.
- To release, tag the merged commit on `main` once it passed check, and push
  the tag:
  `git tag -a v0.1.0 -m v0.1.0 && git push origin v0.1.0`.
  `.github/workflows/release.yml` verifies it, creates the GitHub release
  with generated notes and has pkg.go.dev index it.
- A pushed tag is never moved or deleted: the Go checksum database has
  recorded it, so a moved tag breaks every app that depends on it.
