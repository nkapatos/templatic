package templcsyntax

import (
	"fmt"
	"regexp"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/nkapatos/templatic/internal/markup"
)

// Directive describes an enhancement on a templ element.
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
	targetID   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:-]*$`)
)

func (f *File) analyze(comp *parser.HTMLTemplate, enabled bool) {
	names := map[string]bool{}
	clientCells := map[string]bool{}
	var hasProps bool
	var walk func([]parser.Node, bool, bool)
	walk = func(nodes []parser.Node, repeated, topLevel bool) {
		for _, n := range nodes {
			if el, ok := n.(*parser.Element); ok {
				target := Target{Element: el, Repeated: repeated}
				hooks := map[string]bool{}
				for i, attr := range el.Attributes {
					if cond, ok := attr.(*parser.ConditionalAttribute); ok {
						f.rejectConditionalDirectives(cond.Then)
						f.rejectConditionalDirectives(cond.Else)
					}
					key, value, pos := attribute(attr)
					prefix, suffix, ok := strings.Cut(key, ":")
					if !ok || (prefix != "on" && prefix != "bind" && prefix != "navigate" && prefix != "hook" && prefix != "client") {
						continue
					}
					d, err := directive(key, value, prefix, suffix, attr, enabled)
					if err == nil && d.Kind == "props" {
						switch {
						case !topLevel:
							err = fmt.Errorf("client:props belongs on a top-level element of the component")
						case hasProps:
							err = fmt.Errorf("only one client:props declaration is allowed per component")
						}
						hasProps = true
					}
					if err == nil && d.Kind == "clientCell" {
						switch {
						case !topLevel:
							err = fmt.Errorf("%s belongs on a top-level element of the component", key)
						case clientCells[d.Name]:
							err = fmt.Errorf("duplicate client cell %q", d.Name)
						}
						clientCells[d.Name] = true
					}
					if err == nil && d.Kind == "hook" {
						if hooks[d.Name] {
							err = fmt.Errorf("duplicate hook %q on the same element", d.Name)
						}
						hooks[d.Name] = true
					}
					if err == nil && d.Kind == "navigate" && !canNavigate(el) {
						err = fmt.Errorf("%s belongs on an <a href> or <form method=\"get\">", key)
					}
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
				walk(c.ChildNodes(), repeated || loop, false)
			}
		}
	}
	walk(comp.Children, false, true)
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

func (f *File) rejectConditionalDirectives(attrs []parser.Attribute) {
	for _, attr := range attrs {
		if cond, ok := attr.(*parser.ConditionalAttribute); ok {
			f.rejectConditionalDirectives(cond.Then)
			f.rejectConditionalDirectives(cond.Else)
		}
		key, _, pos := attribute(attr)
		switch {
		case strings.HasPrefix(key, "hook:"):
			f.Diagnostics = append(f.Diagnostics, Diagnostic{pos, key, "hook directives cannot be conditional attributes"})
		case key == "client:props" || strings.HasPrefix(key, "client:cell:"):
			f.Diagnostics = append(f.Diagnostics, Diagnostic{pos, key, key + " cannot be a conditional attribute"})
		}
	}
}

func directive(key, value, prefix, suffix string, attr parser.Attribute, enabled bool) (Directive, error) {
	if !enabled {
		return Directive{}, fmt.Errorf("templatic directive %q belongs in a .templc file", key)
	}
	if prefix == "navigate" {
		if suffix != "to" || !targetID.MatchString(value) {
			return Directive{}, fmt.Errorf("use navigate:to with a literal target element ID")
		}
		return Directive{Kind: "navigate", Name: value}, nil
	}
	if prefix == "client" {
		_, expr := attr.(*parser.ExpressionAttribute)
		if suffix == "props" && expr {
			return Directive{Kind: "props"}, nil
		}
		if name, ok := strings.CutPrefix(suffix, "cell:"); ok && identifier.MatchString(name) && expr {
			return Directive{Kind: "clientCell", Name: name}, nil
		}
		return Directive{}, fmt.Errorf("use client:props={ value } or client:cell:name={ cell } with a Go expression")
	}
	if prefix == "hook" {
		if !markup.ValidName(suffix) {
			return Directive{}, fmt.Errorf("invalid hook name in %q", key)
		}
		switch attr.(type) {
		case *parser.BoolConstantAttribute, *parser.ExpressionAttribute:
			return Directive{Kind: "hook", Name: suffix}, nil
		default:
			return Directive{}, fmt.Errorf("use %s alone or with a Go expression: %s={ args }", key, key)
		}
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

func canNavigate(el *parser.Element) bool {
	switch strings.ToLower(el.Name) {
	case "a":
		for _, attr := range el.Attributes {
			k, _, _ := attribute(attr)
			if strings.EqualFold(k, "href") {
				return true
			}
		}
	case "form":
		for _, attr := range el.Attributes {
			k, v, _ := attribute(attr)
			if strings.EqualFold(k, "method") {
				return strings.EqualFold(v, "get")
			}
		}
		return true // GET is the native default.
	}
	return false
}
