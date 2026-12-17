# templatic dogma

This file is the goal, the definition and the acceptance standard for
templatic. It is dogmatic on purpose. Every design, implementation, test,
document and review is measured against it. Where another document or the
current code disagrees with this file, this file wins.

templatic drifted into a collection of adjacent libraries and left the core
problem unsolved. That drift is over.

## The goal

templatic is the fusion of two proven models into one server-first Go
framework on templ:

- **Modern component-framework developer experience and outcome** — Svelte,
  Solid and React: single-file components; declarative state and reactivity;
  composition; SSR and hydration; server functions/actions; server
  components/islands; compiled client code; standard bundling and loading;
  proper tooling, including LSP, diagnostics and formatting.
- **Phoenix, Elixir, HEEx and LiveView** — server-first rendering, server-owned
  state, server-rendered templates and fragments, live updates over the
  connection, forms and commands, streams and collections, with client
  behavior only where it is needed.

templatic's distinction is that the source of truth is server-first Go on
templ, and the generator produces the client code from the template source:
Lit, idiomorph, JavaScript, TypeScript types, styles and the page bundle. The
developer does not write the parallel client plumbing by hand.

The authoring, component, script, style, loading and bundling expectations are
exactly the same rules and expectations as those frameworks. templatic does
not invent its own substitute rules.

## What templatic is

**templatic is a Go library built on templ.** Not beside templ, not around
templ, and not merely post-processing templ's output. templatic extends templ:
it uses templ's parser, AST, component model and generator as its foundation.

**The generator is the core of templatic.** Its input is a templatic template
file containing fragments, markup, Go logic, scripts and styles. From that one
source it generates the Go output, the client code, the styles and the page
bundle. The template file is the single source of truth.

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

**Component composition works everywhere, including across packages.**
Components own their markup, logic, scripts and styles; composition follows
the normal Go import graph across files, packages and module aliases.
Resource-only components (script/style fragments) contribute to the component
whose template composes them. Normal child components keep their own
resources.

**Client behavior is generated with framework ergonomics.** Component scripts
are part of the component, not raw hand-wired DOM glue. The generator and
runtime own lifecycle, hydration and mounting. There is no bespoke
marker/querySelector auto-mount protocol, no generated app or boot script that
scans the DOM for components, and no manual DOM wiring required of the
developer to make component scripts work.

**Hooks and developer-owned client code are optional.** templatic may offer
hooks, custom scripts and developer-authored client code as additional
developer-experience tooling. That is an add-on on top of the core. It never
replaces, excuses or substitutes for the core generation, and it is not what
defines templatic.

**There is no cross-framework linkage layer.** templatic is not a mechanism
for wiring server markup to external JavaScript frameworks such as HTMX. It
does not exist to generate attributes for other libraries to consume. It
exists to generate the client behavior itself.

## Script, style, loading and bundling rules

These rules are the standard rules of Svelte, Solid, React and comparable
Phoenix/component frameworks. They are not optional and templatic does not
invent alternatives:

- **Component files are source modules, not bundler entries.** A component is
  compiled into the application graph. It is not an entry point, a standalone
  script output or a manifest module fetched on its own.
- **Entry points are pages/routes or the application entry.** The bundler
  follows the import/component graph from the page or app entry.
- **One client JS bundle and one CSS bundle per page/app** are what the page
  loads in the normal case. Shared runtime/vendor chunks or lazy chunks exist
  only as normal code-splitting boundaries of the module graph — never one
  script or one stylesheet per component.
- **Only the components used by the page are included** in that page's client
  bundle (tree-shaken through the normal module graph), not every component in
  the module.
- **The framework runtime is part of the client module graph**, included in or
  imported by the page/client bundle according to normal bundling, not a
  separate custom boot loader that fetches a manifest and dynamically loads
  each component's script.
- **No `boot.js` shim, no manifest-driven per-component script loading, no
  per-component entry files, no per-component CSS outputs, and no custom
  component-loader protocol.** Those are invented mechanisms, not framework
  behavior.
- **Styles** from the components used by the page compile into the page's
  single stylesheet, linked from the document head. Styles are owned by
  components and emitted through the bundler's normal CSS graph.
- **Scripts** from the components used by the page compile into the page's
  client bundle through the normal module graph. Component scripts are not
  mixed into the app's own `client/app.ts` entry and are not named `app-*`;
  `app` is the application's own client entry.
- **Server rendering and client hydration** come from the same template
  source. The server renders the page; the compiled client bundle hydrates and
  runs the component behavior. There is no duplicated hand-written markup or
  duplicate component implementation.
- **Assets are content-hashed and loaded normally** through the standard
  bundler output/manifest; paths are relative/root-relative to the assets
  base, not full origin URLs.
- **A static page does not load unrelated runtime systems** (live channel,
  forms, islands, hooks, collections) merely because they exist in the
  framework. It loads the runtime and component code the page actually needs.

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
- Inventing a parallel mini-runtime, a custom marker/querySelector mount
  protocol, a `boot.js` shim, a manifest-driven per-component loader, a
  generated `app-*` bundle for component scripts, per-component CSS/JS
  entries, or any other substitute for standard framework compilation,
  bundling and loading.
- Using raw hand-written DOM wiring/querySelector glue as the answer to
  component scripts instead of generated framework ergonomics.
- Loading the full historical runtime stack and unrelated features into pages
  that do not use them.
- Fixing only the example instead of the templatic generator/runtime.
- Documenting, planning or implementing a workaround that bypasses this goal.
- Any quick patch, convenience shortcut or local hack that papers over a gap
  instead of restoring the core.

## Acceptance standard

Every change to templatic must satisfy all of these:

1. templatic remains built on templ and extends templ's parser, AST, component
   model and generator; it does not sit beside templ or replace it.
2. A templatic template file holds its fragments, markup, Go logic, scripts
   and styles together as one source.
3. The generator produces the Go output, the client code (including Lit and
   idiomorph usage where needed), the styles and the page bundle from that
   source.
4. Component composition follows the standard Go module/import graph,
   including across packages, with correct resource ownership.
5. The developer does not hand-maintain parallel TypeScript, JavaScript,
   fragments, registrations or extracted hooks files.
6. A page loads one client bundle and one CSS bundle for its used components,
   following standard framework bundling/loading rules — not per-component
   scripts/styles, not a custom boot/manifest loader, not `app-*` scripts for
   generated component code.
7. Component scripts/styles use standard framework ergonomics and generated
   lifecycle/hydration, not a bespoke marker/querySelector protocol or manual
   DOM wiring.
8. A static page does not load unrelated runtime features.
9. Tooling pointed at templatic files behaves as templ's does because the
   language and parser are templ extended.
10. Hooks and developer-owned client code remain optional additions, never the
    core and never a substitute for generation.

If a change fails any of these, it is drift and does not land. There are no
exceptions, no fast paths and no bypasses.
