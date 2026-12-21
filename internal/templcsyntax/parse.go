// Package templcsyntax parses .templ and .templc source with templ's parser,
// lowering templatic's templc component keyword onto templ's AST.
package templcsyntax

import (
	"fmt"
	"regexp"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// TemplcDecl matches a top-level templc component declaration keyword.
var TemplcDecl = regexp.MustCompile(`(?m)^templc([ \t]+)`)

// IsTemplc reports whether rel is a .templc source path.
func IsTemplc(rel string) bool { return strings.HasSuffix(rel, ".templc") }

// File associates templatic directives with their original templ AST nodes.
type File struct {
	*parser.TemplateFile
	Targets     map[*parser.HTMLTemplate][]Target
	Diagnostics []Diagnostic
}

// Parse returns templ's AST and the directive analysis shared by generation and tooling.
func Parse(rel string, src []byte) (*File, error) {
	text := string(src)
	enabled := IsTemplc(rel)
	if enabled {
		// Preserve source offsets by replacing the extra character with a space.
		text = TemplcDecl.ReplaceAllString(text, "templ $1")
	} else if TemplcDecl.MatchString(text) {
		return nil, fmt.Errorf("templc component declarations belong in .templc files")
	}
	tf, err := parser.ParseString(text)
	if err != nil {
		return nil, err
	}
	f := &File{TemplateFile: tf, Targets: make(map[*parser.HTMLTemplate][]Target)}
	for _, node := range tf.Nodes {
		if comp, ok := node.(*parser.HTMLTemplate); ok {
			f.analyze(comp, enabled)
		}
	}
	return f, nil
}
