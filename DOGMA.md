# templatic dogma

This file is the goal, the definition and the acceptance standard for
templatic. It is dogmatic on purpose. Every design, implementation, test,
document and review is measured against it. Where another document or the
current code disagrees with this file, this file wins.

templatic drifted into a collection of adjacent libraries and left the core
problem unsolved. That drift is over.

## The goal

templatic fuses two proven models into one server-first Go framework built on
templ:

- **Modern component frameworks — Svelte, Solid, React.** Single-file
  components; declarative state and reactivity; composition; SSR and
  hydration; server functions and actions; server components and islands;
  generated client code; standard module graphs, bundling and loading; proper
  tooling including LSP, diagnostics and formatting.
- **Phoenix, Elixir, HEEx and LiveView.** Server-first rendering; server-owned
  state; server-rendered templates, components and fragments; live updates
  over the connection; forms and commands; streams and collections; client
  behavior only where it is needed.

templatic's distinction is that the source of truth is server-first Go on
templ, and templatic's generator produces the client from the same template
source: Lit, idiomorph, JavaScript, TypeScript types, styles and the page
bundle. The developer does not hand-write the parallel client plumbing.

The developer experience, outcomes and expectations are the same as those
frameworks. templatic does not invent substitute rules for component
authoring, script/style ownership, composition, loading or bundling.

## What templatic is

**templatic is built on templ and extends templ.** It uses templ's parser,
AST, component model and generator as its foundation. It does not fork templ,
sit beside templ or merely post-process templ's output.

**The generator is the core.** Its input is a templatic template file
containing fragments, markup, Go logic, scripts and styles. From that single
source it lowers the component into server Go and generated client code
(Lit, idiomorph, JS/TS), styles and the bundle. The template file is the
single source of truth.

**templatic generates the client side itself.** It bundles Lit and idiomorph
in its runtime/bootstrap because the generator produces their use: generated
components, live updates, scripts and styles. The developer consumes what
templatic generates; the developer does not hand-author Lit components,
idiomorph wiring, custom-element registrations or extracted script files.

**The authoring unit is the template file.** Markup, fragments, Go logic,
scripts and styles live together in one templatic component file.
Single-file components and co-location are the core model. There are no
left/right TypeScript or JavaScript files, parallel fragments, scaffolded
define modules or extracted hooks files for the developer to maintain.

**Composition is first-class and works everywhere.** Components compose
through the normal Go module and import graph across files, packages and
module aliases. Components own their markup, logic, scripts and styles.
Resource-only script/style fragments contribute to the component whose
template composes them; normal child components keep their own resources.

**Client behavior is generated with framework ergonomics.** Component scripts
are part of the component and are compiled with the framework's lifecycle,
hydration and mounting. The developer does not hand-write DOM querySelector
wiring, marker protocols or component bootstrapping. The generator and runtime
own that wiring.

**Server-first behavior is first-class.** State lives on the server;
server-rendered pages, fragments, components, forms, commands, server
functions/actions, streams and collections are part of the same model as the
client components. Server rendering and client hydration come from the same
template source; there is no duplicated hand-written markup or duplicate
component implementation. Live updates use templatic's runtime with
idiomorph/Lit as generated.

**Hooks and developer-owned client code are optional.** templatic may offer
hooks, custom scripts and developer-authored client code as additional
developer-experience tooling. That is an add-on on top of the core, never a
substitute for generation and never what defines templatic.

**There is no cross-framework linkage layer.** templatic is not a mechanism
for wiring server markup to external JavaScript libraries such as HTMX. It
does not exist to emit attributes for other frameworks to consume. It exists
to generate the client behavior itself.

**templ is templatic's dependency.** App-facing APIs and generated Go go
through templatic's facade so apps depend on templatic, not templ directly;
templ remains templatic's implementation dependency.

## Client output, loading and bundling

These follow the standard rules and expectations of Svelte, Solid, React and
comparable component/Phoenix frameworks. They are not optional and templatic
does not invent alternatives.

- **Entry points are pages/routes or the application entry, never individual
  components.** Components are source modules in the application graph.
- **The bundler follows the normal import/component graph.** Only the
  components used by the page are in that page's client output, tree-shaken
  normally.
- **A page loads one compiled client output and one compiled stylesheet for
  its used components**, with shared runtime/vendor or lazy chunks only as
  normal code-splitting boundaries of the module graph. Never one script or
  one stylesheet per component.
- **Styles** from the page's used components compile through the normal
  bundler CSS graph into that page's stylesheet, linked from the document
  head.
- **Scripts** from the page's used components compile through the normal
  module graph into that page's client output. Generated component scripts
  are not mixed into the app's own `client/app.ts` and are not named `app-*`;
  `app` is the application's own client entry.
- **The framework runtime is part of the client module graph**, included or
  imported according to normal bundling. There is no bespoke boot shim,
  manifest-driven per-component loader, per-component entry output, custom
  marker/querySelector mount protocol or parallel mini-runtime.
- **Assets** are content-hashed and loaded normally through standard bundler
  output and manifest handling. Paths are relative or root-relative to the
  configured assets base, never full origin URLs.
- **A static page loads only the runtime and component code it actually
  uses.** It does not load unrelated live-channel, forms, islands, hooks or
  collection systems merely because the framework contains them.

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
convenient they look in isolation.

- Splitting templatic into disjointed libraries — live state, UI attribute
  helpers, a generic bundler, a plugin host, a runtime — that sit adjacent to
  templ instead of forming one system on top of it.
- Hard-coded or manual attributes and conventions the developer must write to
  wire behavior the generator is supposed to emit.
- Stripping scripts or styles out of the template file and requiring the
  developer to maintain them, or any left/right file split or parallel
  fragments.
- Treating integration with external JavaScript frameworks as the purpose.
- Treating the runtime, live-state machinery, CLI or plugin system as the
  product while the template language and generator stay thin.
- Raw hand-written DOM querySelector/wiring glue as the answer to component
  scripts instead of generated framework ergonomics.
- Inventing a parallel mini-runtime, custom marker/mount protocol, boot shim,
  manifest-driven per-component loader, generated `app-*` bundle for component
  scripts, per-component CSS/JS entries, or any other substitute for standard
  framework compilation, bundling and loading.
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
3. The generator produces the Go output, the generated client code (including
   Lit and idiomorph usage where needed), the styles and the page bundle from
   that source.
4. Composition follows the normal Go module/import graph, including across
   packages, with correct resource ownership.
5. The developer does not hand-maintain parallel TypeScript, JavaScript,
   fragments, registrations or extracted hooks files, and does not hand-write
   DOM querySelector/mounting glue for generated components.
6. A page loads one compiled client output and one compiled stylesheet for its
   used components, following standard framework bundling/loading rules — not
   per-component entries, not a custom boot/manifest component loader, not
   `app-*` scripts for generated component code.
7. Server rendering and client hydration come from the same template source,
   with server-first state, fragments, forms/commands, server functions/actions
   and live updates integrated in the same model.
8. A static page loads only the runtime and component code it uses.
9. App-facing APIs and generated Go go through templatic's facade; apps depend
   on templatic, not templ directly.
10. Tooling pointed at templatic files behaves as templ's does because the
    language and parser are templ extended.
11. Hooks and developer-owned client code remain optional additions, never the
    core and never a substitute for generation.

If a change fails any of these, it is drift and does not land. There are no
exceptions, no fast paths and no bypasses.
