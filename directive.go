package templatic

import "github.com/a-h/templ"

// Text marks an element whose text is bound to a script signal.
// It is a compiler directive: templatic generate lowers it into direct client code.
func Text(name string) templ.Attributes {
	panic("templatic: Text is a compile-time directive; run templatic generate")
}

// Model marks a form control bound to a script signal.
// It is a compiler directive: templatic generate lowers it into direct client code.
func Model(name string) templ.Attributes {
	panic("templatic: Model is a compile-time directive; run templatic generate")
}

// Show marks an element whose visibility is bound to a script signal.
// It is a compiler directive: templatic generate lowers it into direct client code.
func Show(name string) templ.Attributes {
	panic("templatic: Show is a compile-time directive; run templatic generate")
}

// On marks an element event bound to a script handler.
// It is a compiler directive: templatic generate lowers it into direct client code.
func On(event, handler string) templ.Attributes {
	panic("templatic: On is a compile-time directive; run templatic generate")
}
