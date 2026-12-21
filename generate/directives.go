package generate

import (
	"fmt"
	"strconv"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
)

type clientBinding struct {
	Kind  string // text, value, show, on
	Ref   string
	Name  string // signal or handler identifier
	Event string
}

// compileDirectives lowers templatic's first-class template directives
// (bind:text, bind:value, bind:show, on:<event>) into generated element refs
// and direct client binding descriptors. The directive attributes are removed
// from the SSR markup.
func compileDirectives(ci *compInfo, componentID string) ([]clientBinding, error) {
	prefix := sanitizeID(componentID) + "_"
	var out []clientBinding
	nextRef := 0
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
			var ref string
			var events []clientBinding
			for _, a := range el.Attributes {
				ca, ok := a.(*parser.ConstantAttribute)
				if !ok {
					attrs = append(attrs, a)
					continue
				}
				key := ca.Key.String()
				var b clientBinding
				switch {
				case key == "bind:text":
					b = clientBinding{Kind: "text", Name: ca.Value}
				case key == "bind:value":
					b = clientBinding{Kind: "value", Name: ca.Value}
				case key == "bind:show":
					b = clientBinding{Kind: "show", Name: ca.Value}
				case strings.HasPrefix(key, "bind:"):
					return fmt.Errorf("%s: unknown binding directive %q", ci.name, key)
				case strings.HasPrefix(key, "on:"):
					event := strings.ToLower(strings.TrimPrefix(key, "on:"))
					if !validEventName(event) {
						return fmt.Errorf("%s: invalid event in %q", ci.name, key)
					}
					b = clientBinding{Kind: "on", Name: ca.Value, Event: event}
				default:
					attrs = append(attrs, a)
					continue
				}
				if !validBindingName(b.Name) {
					return fmt.Errorf("%s: %s must name a script identifier, got %q", ci.name, key, ca.Value)
				}
				if ref == "" {
					ref = prefix + "r" + strconv.Itoa(nextRef)
					nextRef++
					attrs = append(attrs, &parser.ConstantAttribute{
						Key:   parser.ConstantAttributeKey{Name: "data-tc-ref"},
						Value: ref,
					})
				}
				b.Ref = ref
				if b.Kind == "on" {
					events = append(events, b)
				} else {
					out = append(out, b)
				}
			}
			// An input handler must see the updated value regardless of attribute order.
			out = append(out, events...)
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
