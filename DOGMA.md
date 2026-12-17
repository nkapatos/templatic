# templatic dogma

This file is the goal, the definition and the acceptance standard for
templatic. It is dogmatic on purpose. Every design, implementation, test,
document and review is measured against it. Where another document or the
current code disagrees with this file, this file wins.

templatic drifted into a collection of adjacent libraries and left the core
problem unsolved. That drift is over.

## What templatic is

**templatic is a Go library built on templ.** Not beside templ, not around
templ, and not merely post-processing templ's output. templatic extends templ:
it uses templ's parser, AST, component model and generator as its foundation.

**The generator is the core of templatic.** Its input is a templatic template
file containing fragments, markup, Go logic, scripts and styles. From that one
source it generates the Go output, the client code, the styles and the bundle.
The template file is the single source of truth.

**templatic generates the client side.** templatic's runtime and bootstrap
bundle Lit and idiomorph because templatic generates their use: the
components, the live updates, the scripts and the styles come from the
generator. The developer consumes what templatic generates; the developer
does not write Lit components, idiomorph wiring, custom-element registrations
or extracted script files by hand.

**The authoring unit is the template file.** Fragments, Go logic, scripts and
styles live together in the templatic template file. Single-file components
and co-location are the core model. There are no left/right TypeScript or
JavaScript files, no parallel fragments, no scaffolded define modules and no
extracted hooks files for the developer to maintain.

**Hooks and developer-owned client code are optional.** templatic may offer
hooks, custom scripts and developer-authored client code as additional
developer-experience tooling. That is an add-on on top of the core. It never
replaces, excuses or substitutes for the core generation, and it is not what
defines templatic.

**There is no cross-framework linkage layer.** templatic is not a mechanism
for wiring server markup to external JavaScript frameworks such as HTMX. It
does not exist to generate attributes for other libraries to consume. It
exists to generate the client behavior itself.

## Language and tooling

**The templatic template language is an extension of templ.** It is built
directly on templ's parser and AST, extending them for templatic constructs.
Whether the file extension is `.templ` or a templatic-specific extension is
not the dogma; behaving as templ extended is.

**Tooling behaves as templ's does.** An LSP, formatter, diagnostic engine or
editor pointed at templatic files must perform comparably to templ's, because
the layer underneath is templ's parser and AST extended, not a separate
language, preprocessor or parallel implementation. Extending templ includes
extending its tooling story.

## What is drift

The following are drift. None of them is acceptable, no matter how useful or
convenient they look in isolation:

- Splitting templatic into disjointed libraries — live state, UI attribute
  helpers, a generic bundler, a plugin host, a runtime — that only sit
  adjacent to templ instead of forming one system on top of it.
- Hard-coded or manual attributes and conventions the developer must write to
  wire behavior the generator is supposed to emit.
- Stripping scripts or styles out of the template file and requiring the
  developer to maintain them, or any other left/right file split or parallel
  fragments.
- Treating integration with external JavaScript frameworks as the purpose.
- Treating the runtime, the live-state machinery, the CLI or the plugin
  system as the product while the template language and generator stay thin.
- Documenting, planning or implementing a workaround that bypasses this goal.
- Any quick patch that papers over a gap instead of restoring the core.

## Acceptance standard

Every change to templatic must satisfy all of these:

1. templatic remains built on templ and extends templ's parser, AST, component
   model and generator; it does not sit beside templ or replace it.
2. A templatic template file holds its fragments, markup, Go logic, scripts
   and styles together as one source.
3. The generator produces the Go output, the client code (including Lit and
   idiomorph usage where needed), the styles and the bundle from that source.
4. The developer does not hand-maintain parallel TypeScript, JavaScript,
   fragments, registrations or extracted hooks files.
5. Tooling pointed at templatic files behaves as templ's does because the
   language and parser are templ extended.
6. Hooks and developer-owned client code remain optional additions, never the
   core and never a substitute for generation.

If a change fails any of these, it is drift and does not land. There are no
exceptions, no fast paths and no bypasses.
