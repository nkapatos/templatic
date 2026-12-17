# tree-sitter-templc

Tree-sitter grammar for `.templc` files: templ's grammar extended with the
`templc` component keyword and templatic directive attributes (`bind:*`, `on:*`).

Based on [vrischmann/tree-sitter-templ](https://github.com/vrischmann/tree-sitter-templ)
(MIT); see LICENSE.

Generated parser: `parser/templc.so` built from `src/`.

```sh
npx tree-sitter-cli@0.24.6 generate
cc -shared -fPIC -Isrc src/parser.c src/scanner.c -o parser/templc.so
```
