package generate

import (
	"strconv"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/nkapatos/templatic/internal/templcsyntax"
)

type clientBinding struct {
	templcsyntax.Directive
	Ref      string
	Tag      string
	Repeated bool
}

// compileDirectives replaces the directives on each element with one shared target.
func compileDirectives(targets []templcsyntax.Target, componentID string) []clientBinding {
	prefix := sanitizeID(componentID) + "_r"
	var out []clientBinding
	for i, target := range targets {
		ref := prefix + strconv.Itoa(i)
		el := target.Element
		attrs := el.Attributes[:0]
		start := 0
		var events []clientBinding
		for _, d := range target.Directives {
			attrs = append(attrs, el.Attributes[start:d.Index]...)
			start = d.Index + 1
			b := clientBinding{Directive: d, Ref: ref, Tag: el.Name, Repeated: target.Repeated}
			if d.Kind == "on" {
				events = append(events, b)
			} else {
				out = append(out, b)
			}
		}
		// Input handlers must see the updated value regardless of attribute order.
		out = append(out, events...)
		attrs = append(attrs, el.Attributes[start:]...)
		el.Attributes = append(attrs, &parser.ConstantAttribute{
			Key:   parser.ConstantAttributeKey{Name: "data-tc-ref"},
			Value: ref,
		})
	}
	return out
}
