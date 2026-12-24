package generate

import (
	"fmt"
	"go/types"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

func isFormAction(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == liveImport && obj.Name() == "FormAction"
}

func (c typedAttrCandidate) lowerFormAction(rel string) error {
	if c.element == nil || !strings.EqualFold(c.element.Name, "form") || !strings.EqualFold(c.original.Key.String(), "action") || c.conditional || !hasPostMethod(c.element) {
		pos := c.original.Range.From
		return fmt.Errorf("%s:%d:%d: a command action belongs on a <form> with method=\"post\"", rel, pos.Line+1, pos.Col+1)
	}
	*c.slot = c.spread("templruntime.FormActionAttrs(" + c.expr + ")")
	token := &parser.TemplElementExpression{Expression: parser.Expression{Value: "templruntime.FormSubmitToken()"}}
	c.element.Children = append([]parser.Node{token}, c.element.Children...)
	return nil
}

func hasPostMethod(el *parser.Element) bool {
	for _, attr := range el.Attributes {
		if a, ok := attr.(*parser.ConstantAttribute); ok && strings.EqualFold(a.Key.String(), "method") {
			return strings.EqualFold(a.Value, "post")
		}
	}
	return false
}
