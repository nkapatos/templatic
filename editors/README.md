# templatic editor support

This directory contains:

- `tree-sitter-templc/` — tree-sitter grammar for `.templc` files, based on
  `vrischmann/tree-sitter-templ` (MIT).
- `nvim/` — Neovim runtime files: filetype detection, tree-sitter parser/queries,
  and a plugin that starts editor integration for `.templc`.
- `../cmd/templatic-lsp` — templatic's language server.
- `build.sh` — compiles the tree-sitter parser and builds `bin/templatic-lsp`.

## Neovim

Build the parser and LSP:

```sh
/workspace/templatic/editors/build.sh
```

Add the runtime directory before plugins load:

```lua
vim.opt.runtimepath:prepend("/workspace/templatic/editors/nvim")
```

The plugin uses `/workspace/templatic/bin/templatic-lsp` by default; override
it with `TEMPLATIC_LSP`. Use `:TemplaticLsp` to attach the server to a plain
`.templ` buffer manually.

For lazy.nvim:

```lua
{ dir = "/workspace/templatic/editors/nvim", name = "templatic" }
```
