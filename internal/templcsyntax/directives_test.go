package templcsyntax

import (
	"strings"
	"testing"
)

func TestClientInputDirectiveDiagnostics(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{`<p client:props={ value }>Note</p>`, ""},
		{`<p client:props="value">Note</p>`, "with a Go expression"},
		{`<div><p client:props={ value }>Note</p></div>`, "on a top-level element"},
		{`<p client:props={ value }></p><p client:props={ value }></p>`, "only one client:props"},
		{`<p if yes { client:props={ value } }>Note</p>`, "cannot be a conditional attribute"},
		{`<p client:props={ value } client:cell:pulse={ cell }>Note</p>`, ""},
		{`<p client:cell:pulse="cell">Note</p>`, "with a Go expression"},
		{`<div><p client:cell:pulse={ cell }>Note</p></div>`, "on a top-level element"},
		{`<p client:cell:pulse={ cell }></p><p client:cell:pulse={ other }></p>`, "duplicate client cell"},
		{`<p if yes { client:cell:pulse={ cell } }>Note</p>`, "cannot be a conditional attribute"},
	} {
		t.Run(tt.body, func(t *testing.T) {
			f, err := Parse("note.templc", []byte("package demo\n\ntemplc Note(value any, yes bool) {\n\t"+tt.body+"\n}\n"))
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" {
				if len(f.Diagnostics) != 0 {
					t.Fatalf("unexpected diagnostics: %+v", f.Diagnostics)
				}
			} else if len(f.Diagnostics) != 1 || !strings.Contains(f.Diagnostics[0].Message, tt.want) {
				t.Fatalf("diagnostics: %+v; want %q", f.Diagnostics, tt.want)
			}
		})
	}
}

func TestHookDirectiveDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		name, file, attrs, want string
	}{
		{"bare and expression", "note.templc", `hook:tip={ label } hook:count`, ""},
		{"plain templ", "note.templ", `hook:tip`, "belongs in a .templc file"},
		{"duplicate", "note.templc", `hook:tip hook:tip={ label }`, `duplicate hook "tip"`},
		{"invalid name", "note.templc", `hook:tip:extra`, "invalid hook name"},
		{"literal value", "note.templc", `hook:tip="label"`, "with a Go expression"},
		{"boolean expression", "note.templc", `hook:tip?={ true }`, "with a Go expression"},
		{"conditional attribute", "note.templc", `if yes { hook:tip }`, "cannot be conditional"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			source := "package demo\n\ntempl Note(label string, yes bool) {\n\t<p " + tt.attrs + ">Note</p>\n}\n"
			f, err := Parse(tt.file, []byte(source))
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" {
				if len(f.Diagnostics) != 0 {
					t.Fatalf("unexpected diagnostics: %+v", f.Diagnostics)
				}
			} else if len(f.Diagnostics) != 1 || !strings.Contains(f.Diagnostics[0].Message, tt.want) {
				t.Fatalf("diagnostics: %+v; want %q", f.Diagnostics, tt.want)
			}
		})
	}
}
