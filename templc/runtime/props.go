package runtime

import (
	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/templ"
)

// ClientProps renders the payload selected by a client:props declaration.
func ClientProps(id string, value any) templ.Component {
	return templatic.ComponentProps(id, value)
}
