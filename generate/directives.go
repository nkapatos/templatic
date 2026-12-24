package generate

import (
	"strconv"
	"strings"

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
func compileDirectives(targets []templcsyntax.Target, componentID string) ([]clientBinding, bool, *propsProjection, []cellBinding) {
	prefix := sanitizeID(componentID) + "_r"
	var out []clientBinding
	var navigation bool
	var projection *propsProjection
	var cells []cellBinding
	for i, target := range targets {
		ref := prefix + strconv.Itoa(i)
		el := target.Element
		attrs := el.Attributes[:0]
		start := 0
		var events []clientBinding
		var names, args []string
		var firstArg *parser.ExpressionAttribute
		bound := false
		for _, d := range target.Directives {
			attrs = append(attrs, el.Attributes[start:d.Index]...)
			start = d.Index + 1
			if d.Kind == "props" {
				projection = &propsProjection{el, el.Attributes[d.Index].(*parser.ExpressionAttribute)}
				continue
			}
			if d.Kind == "clientCell" {
				cells = append(cells, cellBinding{name: d.Name, element: el, attr: el.Attributes[d.Index].(*parser.ExpressionAttribute)})
				continue
			}
			if d.Kind == "navigate" {
				navigation = true
				attrs = append(attrs, &parser.ConstantAttribute{
					Key: parser.ConstantAttributeKey{Name: "data-tc-navigate"}, Value: d.Name,
				})
				continue
			}
			if d.Kind == "hook" {
				names = append(names, d.Name)
				if a, ok := el.Attributes[d.Index].(*parser.ExpressionAttribute); ok {
					if firstArg == nil {
						firstArg = a
					}
					args = append(args, strconv.Quote(d.Name)+": ("+a.Expression.Value+")")
				}
				continue
			}
			bound = true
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
		if len(names) != 0 {
			attrs = append(attrs, &parser.ConstantAttribute{
				Key: parser.ConstantAttributeKey{Name: "data-tc-hook"}, Value: strings.Join(names, " "),
			})
		}
		if firstArg != nil {
			arg := firstArg.Expression.Value
			if len(names) > 1 {
				arg = "map[string]any{" + strings.Join(args, ", ") + "}"
			}
			lowered := *firstArg
			lowered.Key = parser.ConstantAttributeKey{Name: "data-tc-hook-args"}
			lowered.Expression.Value = "templruntime.HookArgs(" + arg + ")"
			attrs = append(attrs, &lowered)
		}
		el.Attributes = attrs
		if bound {
			el.Attributes = append(attrs, &parser.ConstantAttribute{
				Key:   parser.ConstantAttributeKey{Name: "data-tc-ref"},
				Value: ref,
			})
		}
	}
	return out, navigation, projection, cells
}
