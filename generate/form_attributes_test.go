package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedFormAction(t *testing.T) {
	opts := testAppOpts(t)
	path := filepath.Join(opts.Root, "widgets", "page.templc")
	const src = `package widgets

import "github.com/nkapatos/templatic/live"

type Input struct { Amount int }

var add = live.NewCommand[Input]("test.add")

templc Page() {
	@AddForm(add.Action("/add"))
}

templc AddForm(action live.FormAction) {
	<form method="post" action={ action }>
		<input name="amount" type="number" required/>
		<button type="submit">Add</button>
	</form>
	<form method="get" action={ "/search" }><input name="q"/></form>
}
`
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(src)
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	out := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	for _, want := range []string{"FormActionAttrs(action)", "FormSubmitToken()", "/search"} {
		if !strings.Contains(out, want) {
			t.Errorf("form Go missing %s", want)
		}
	}
	entry := read(t, filepath.Join(opts.Root, GenDir, "pages", "widgets", "Page.ts"))
	if !strings.Contains(entry, "wireForms();") || !strings.Contains(entry, "startLive();") {
		t.Fatalf("form page must wire forms and live updates:\n%s", entry)
	}
	for _, replacement := range []string{`<form method="get" action={ action }>`, `<form action={ action }>`} {
		write(strings.Replace(src, `<form method="post" action={ action }>`, replacement, 1))
		if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), `a command action belongs on a <form> with method="post"`) {
			t.Errorf("invalid typed form %s: %v", replacement, err)
		}
	}
}
