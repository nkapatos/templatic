# templatic editor support

This directory contains:

- `tree-sitter-templc/` — tree-sitter grammar for `.templc` files, based on
  `vrischmann/tree-sitter-templ` (MIT), extended with the `templc` component
  keyword and templatic directive attributes (`bind:*`, `on:*`).
- `nvim/` — Neovim runtime files: filetype detection, tree-sitter parser/queries,
  and a plugin that starts tree-sitter and the templatic LSP for `.templc`.
- `../cmd/templatic-lsp` — templatic's LSP server for `.templc` and `.templ`.
- `build.sh` — compiles the tree-sitter parser (`parser/templc.so`, ABI 14) and
  builds `bin/templatic-lsp`.

## Neovim

Build the parser and LSP:

```sh
/workspace/templatic/editors/build.sh
```

Add the runtime directory before plugins load:

```lua
vim.opt.runtimepath:prepend("/workspace/templatic/editors/nvim")
```

That gives `.templc` files:

- `filetype=templc`
- tree-sitter syntax/highlighting via `parser/templc.so` and `queries/templc/`
- the `templatic` LSP on `FileType templc` (uses
  `/workspace/templatic/bin/templatic-lsp`, override with `TEMPLATIC_LSP`)

The LSP provides templc/templ parsing diagnostics, directive validation,
`bind:*`/`on:*` completions, script-symbol completions, hover docs, and
component document symbols. Run `:TemplaticLsp` to attach it to a plain
`.templ` buffer too.

For lazy.nvim:

```lua
{ dir = "/workspace/templatic/editors/nvim", name = "templatic" }
```
