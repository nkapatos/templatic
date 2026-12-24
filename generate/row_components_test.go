package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScriptedTableRowKeepsItsNativeRoot(t *testing.T) {
	opts := testAppOpts(t)
	opts.SkipBundle = true
	path := filepath.Join(opts.Root, "widgets", "rows.templc")
	const source = `package widgets

templc Row() {
	<tr on:click="mark">
		<th scope="row">Name</th>
		<td bind:text="marks">0</td>
	</tr>
	<script>
		const marks = state(0);
		const mark = () => { marks.value++; };
	</script>
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	goOut := read(t, filepath.Join(opts.Root, "widgets", "rows_templc.go"))
	for _, want := range []string{
		`<tr data-tc-ref=\"widgets_Row_r0\" data-tc-scope=\"tc-widgets-row\"><th scope=\"row\"><tc-widgets-row hidden></tc-widgets-row>Name</th>`,
		`<td data-tc-ref=\"widgets_Row_r1\">0</td></tr>`,
	} {
		if !strings.Contains(goOut, want) {
			t.Fatalf("generated row missing %s:\n%s", want, goOut)
		}
	}
	js := read(t, filepath.Join(opts.Root, GenDir, "components", "widgets_Row.ts"))
	for _, want := range []string{"extends ComponentElement", `rootSelector = "tr[data-tc-scope=tc-widgets-row]"`} {
		if !strings.Contains(js, want) {
			t.Fatalf("generated module missing %s:\n%s", want, js)
		}
	}
}

func TestUnsupportedScriptedTableRowReportsWhy(t *testing.T) {
	for _, tt := range []struct {
		name, markup, message string
	}{
		{"no direct cell", "<tr>\nif ok {\n<td>One</td>\n}\n</tr>", "a scripted <tr> needs a direct <td> or <th>"},
		{"conditional row", "if ok {\n<tr><td>One</td></tr>\n}", "a scripted table row component must render a single literal <tr> root"},
		{"multiple rows", "<tr><td>One</td></tr><tr><td>Two</td></tr>", "a scripted table row component must render a single literal <tr> root"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := testAppOpts(t)
			path := filepath.Join(opts.Root, "widgets", "rows.templc")
			src := "package widgets\n\ntemplc Row(ok bool) {\n " + tt.markup + "\n <script>const marks = state(0);</script>\n}\n"
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "widgets/rows.templc: Row: "+tt.message) {
				t.Fatalf("Run error = %v, want %q", err, tt.message)
			}
		})
	}
}
