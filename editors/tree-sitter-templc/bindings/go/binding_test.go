package tree_sitter_templc_test

import (
	"testing"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_templc "github.com/tree-sitter/tree-sitter-templc/bindings/go"
)

func TestCanLoadGrammar(t *testing.T) {
	language := tree_sitter.NewLanguage(tree_sitter_templc.Language())
	if language == nil {
		t.Errorf("Error loading Templc grammar")
	}
}
