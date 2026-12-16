package components

import (
	"github.com/a-h/templ"
)

// PageModules is the server component that declares the generated page-module
// entries a page needs. It emits non-executable JSON data; the head runtime
// reads it and resolves the named entries through the manifest.
func PageModules(names ...string) templ.Component {
	return templ.JSONScript("tc-page", struct {
		Modules []string `json:"modules"`
	}{Modules: names}).WithType("application/tc-page")
}
