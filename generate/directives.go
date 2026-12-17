package generate

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

type clientBinding struct {
	Kind    string // text, model, show, on
	Ref     string
	Name    string // signal or handler identifier
	Event   string
	Element *parser.Element
}

// compileDirectives lowers templatic binding directives in the component AST
// into generated element refs and direct client binding descriptors.
func compileDirectives(ci *compInfo, componentID string) ([]clientBinding, error) {
	prefix := sanitizeID(componentID) + "_"
	aliases := map[string]bool{}
	for name, p := range ci.file.imports {
		if p == templaticImport {
			aliases[name] = true
		}
	}
	if len(aliases) == 0 {
		return nil, nil
	}
	var out []clientBinding
	strArg := func(call *ast.CallExpr, i int) (string, error) {
		if i >= len(call.Args) {
			return "", fmt.Errorf("directive needs %d string arguments", i+1)
		}
		lit, ok := call.Args[i].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", fmt.Errorf("directive argument %d must be a string literal", i+1)
		}
		v, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", err
		}
		return v, nil
	}
	var walk func([]parser.Node) error
	walk = func(nodes []parser.Node) error {
		for _, n := range nodes {
			el, ok := n.(*parser.Element)
			if !ok {
				if c, ok := n.(parser.CompositeNode); ok {
					if err := walk(c.ChildNodes()); err != nil {
						return err
					}
				}
				continue
			}
			var attrs []parser.Attribute
			for _, a := range el.Attributes {
				sa, ok := a.(*parser.SpreadAttributes)
				if !ok {
					attrs = append(attrs, a)
					continue
				}
				expr, err := goparser.ParseExpr(sa.Expression.Value)
				if err != nil {
					attrs = append(attrs, a)
					continue
				}
				call, ok := expr.(*ast.CallExpr)
				if !ok {
					attrs = append(attrs, a)
					continue
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					attrs = append(attrs, a)
					continue
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || !aliases[id.Name] {
					attrs = append(attrs, a)
					continue
				}
				var b clientBinding
				switch sel.Sel.Name {
				case "Text", "Model", "Show":
					name, err := strArg(call, 0)
					if err != nil {
						return fmt.Errorf("%s.%s: %w", id.Name, sel.Sel.Name, err)
					}
					b = clientBinding{Kind: strings.ToLower(sel.Sel.Name), Name: name}
				case "On":
					event, err := strArg(call, 0)
					if err != nil {
						return fmt.Errorf("%s.On: %w", id.Name, err)
					}
					handler, err := strArg(call, 1)
					if err != nil {
						return fmt.Errorf("%s.On: %w", id.Name, err)
					}
					b = clientBinding{Kind: "on", Name: handler, Event: strings.ToLower(event)}
				default:
					attrs = append(attrs, a)
					continue
				}
				if !validBindingName(b.Name) {
					return fmt.Errorf("directive %s: invalid script identifier %q", sel.Sel.Name, b.Name)
				}
				if b.Kind == "on" && !validEventName(b.Event) {
					return fmt.Errorf("directive On: invalid event name %q", b.Event)
				}
				b.Ref = prefix + "r" + strconv.Itoa(len(out))
				out = append(out, b)
				attrs = append(attrs, &parser.ConstantAttribute{
					Key:   parser.ConstantAttributeKey{Name: "data-tc-ref"},
					Value: b.Ref,
				})
				// Remember the element for later ref checks; AST already carries the attribute.
				_ = el
			}
			el.Attributes = attrs
			if err := walk(el.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(ci.comp.Children); err != nil {
		return nil, err
	}
	return out, nil
}

func validBindingName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9'
		if !ok {
			return false
		}
	}
	return true
}

func validEventName(s string) bool {
	if s == "" || strings.HasPrefix(s, "data-") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}
