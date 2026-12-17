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

// Parse parses source at rel. Plain .templ accepts only templ's language;
// .templc additionally accepts the templc keyword, preserving positions by
// substituting an equal-length "templ " prefix before templ's parser runs.
func Parse(rel string, src []byte) (*parser.TemplateFile, error) {
	text := string(src)
	if !IsTemplc(rel) {
		if TemplcDecl.MatchString(text) {
			return nil, fmt.Errorf("templc component declarations belong in .templc files")
		}
		return parser.ParseString(text)
	}
	return parser.ParseString(TemplcDecl.ReplaceAllString(text, "templ $1"))
}
