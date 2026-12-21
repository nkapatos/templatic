package templcsyntax

import (
	"fmt"
	"regexp"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

// Directive describes a binding or event on a templ element.
type Directive struct {
	Index int
	Kind  string
	Name  string
	Event string
}

// Target groups directives on one element, including its enclosing loop context.
type Target struct {
	Element    *parser.Element
	Repeated   bool
	Directives []Directive
}

// Diagnostic identifies a template language error at its source attribute.
type Diagnostic struct {
	Position parser.Position
	Key      string
	Message  string
}

var (
	identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
	eventName  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

func (f *File) analyze(comp *parser.HTMLTemplate, enabled bool) {
	names := map[string]bool{}
	var walk func([]parser.Node, bool)
	walk = func(nodes []parser.Node, repeated bool) {
		for _, n := range nodes {
			if el, ok := n.(*parser.Element); ok {
				target := Target{Element: el, Repeated: repeated}
				for i, attr := range el.Attributes {
					key, value, pos := attribute(attr)
					prefix, suffix, ok := strings.Cut(key, ":")
					if !ok || (prefix != "on" && prefix != "bind") {
						continue
					}
					d, err := directive(key, value, prefix, suffix, enabled)
					if err == nil && d.Kind == "this" {
						if names[value] {
							err = fmt.Errorf("duplicate element ref %q", value)
						}
						names[value] = true
					}
					if err != nil {
						f.Diagnostics = append(f.Diagnostics, Diagnostic{pos, key, err.Error()})
						continue
					}
					d.Index = i
					target.Directives = append(target.Directives, d)
				}
				if len(target.Directives) != 0 {
					f.Targets[comp] = append(f.Targets[comp], target)
				}
			}
			if c, ok := n.(parser.CompositeNode); ok {
				_, loop := n.(*parser.ForExpression)
				walk(c.ChildNodes(), repeated || loop)
			}
		}
	}
	walk(comp.Children, false)
}

func attribute(attr parser.Attribute) (key, value string, pos parser.Position) {
	switch a := attr.(type) {
	case *parser.ConstantAttribute:
		return a.Key.String(), a.Value, a.Range.From
	case *parser.BoolConstantAttribute:
		return a.Key.String(), "", a.Range.From
	case *parser.ExpressionAttribute:
		return a.Key.String(), "", a.AttributeStartRange.From
	case *parser.BoolExpressionAttribute:
		return a.Key.String(), "", a.Range.From
	}
	return "", "", parser.Position{}
}

func directive(key, value, prefix, suffix string, enabled bool) (Directive, error) {
	if !enabled {
		return Directive{}, fmt.Errorf("templatic directive %q belongs in a .templc file", key)
	}
	d := Directive{Kind: suffix, Name: value}
	if prefix == "on" {
		d.Kind, d.Event = "on", strings.ToLower(suffix)
		if !eventName.MatchString(d.Event) || strings.HasPrefix(d.Event, "data-") || strings.HasSuffix(d.Event, ".") {
			return Directive{}, fmt.Errorf("invalid event in %q", key)
		}
	} else {
		switch suffix {
		case "this", "text", "value", "show":
		default:
			return Directive{}, fmt.Errorf("unknown binding directive %q", key)
		}
	}
	if !identifier.MatchString(value) {
		return Directive{}, fmt.Errorf("%s must name a script identifier, got %q", key, value)
	}
	return d, nil
}
