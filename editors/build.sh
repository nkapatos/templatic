#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p editors/tree-sitter-templc/parser editors/nvim/parser editors/nvim/queries/templc
cc -shared -fPIC -Ieditors/tree-sitter-templc/src \
	editors/tree-sitter-templc/src/parser.c editors/tree-sitter-templc/src/scanner.c \
	-o editors/tree-sitter-templc/parser/templc.so
cp editors/tree-sitter-templc/parser/templc.so editors/nvim/parser/templc.so
cp editors/tree-sitter-templc/queries/templc/*.scm editors/nvim/queries/templc/
go build -o bin/templatic-lsp ./cmd/templatic-lsp
