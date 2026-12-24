package generate

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nkapatos/templatic/internal/testapp"
)

const cardTempl = `package views

templc Card(props %s) {
	<div client:props={ props }></div>
	<script>const x = state(0);</script>
}
`

func runModuleApp(t *testing.T, files map[string]string) (Options, error) {
	t.Helper()
	dir := t.TempDir()
	testapp.WriteModule(t, dir, "example.test/app")
	writeFiles(t, dir, files)
	opts := Options{Root: dir, SkipBundle: true}
	_, err := Run(opts)
	return opts, err
}

func TestPropsTypeFromAnotherPackage(t *testing.T) {
	opts, err := runModuleApp(t, map[string]string{
		"views/card.templc": fmt.Sprintf(cardTempl, "Props"),
		"views/props.go":    "package views\n\nimport \"example.test/app/model\"\n\ntype Props = model.Props\n",
		"model/model.go": `package model

import "example.test/app/geo"

type Props struct {
	Name  string    ` + "`json:\"name\"`" + `
	Where geo.Point ` + "`json:\"where\"`" + `
	geo.Label
}
`,
		"geo/geo.go": `package geo

type Point struct{ Lat, Lng float64 }

type Label struct{ Text string ` + "`json:\"text\"`" + ` }
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(opts.Root, ".templatic", "components", "views_Card.types.ts"))
	for _, want := range []string{
		"export interface ClientProps {\n  name: string;\n  where: Point;\n  text: string;\n}",
		"export interface Point {\n  Lat: number;\n  Lng: number;\n}",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "unknown") {
		t.Fatalf("cross-package types must resolve:\n%s", got)
	}
}

func TestCommandInputTypeFromAnotherPackage(t *testing.T) {
	dir := t.TempDir()
	testapp.WriteModule(t, dir, "example.test/app")
	gomod := read(t, filepath.Join(dir, "go.mod"))
	writeFiles(t, dir, map[string]string{
		"go.mod":         gomod + "\nrequire example.test/dep v0.0.0\n\nreplace example.test/dep => ./dep\n",
		"dep/go.mod":     "module example.test/dep\n\ngo 1.27.5\n",
		"dep/dep.go":     "package dep\n\ntype Ext struct {\n\tID int `json:\"id\"`\n}\n",
		"model/model.go": "package model\n\ntype Add struct {\n\tText string `json:\"text\"`\n}\n",
		"todo/todo.go": `package todo

import (
	"github.com/nkapatos/templatic/live"

	"example.test/app/model"
	"example.test/dep"
)

type Add = model.Add

var (
	A = live.NewCommand[Add]("todo.add")
	E = live.NewCommand[dep.Ext]("todo.ext")
)
`,
	})
	if err := writeCommandsTS(Options{Root: dir}, mustLoad(t, dir)); err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(dir, ".templatic", "commands.ts"))
	for _, want := range []string{
		"export declare namespace model {\n\tinterface Add {\n\t\ttext: string;\n\t}\n}",
		"export declare namespace dep {\n\tinterface Ext {\n\t\tid: number;\n\t}\n}",
		`"todo.add": model.Add;`,
		`"todo.ext": dep.Ext;`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("commands.ts missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "note:") {
		t.Fatalf("nothing should fall back:\n%s", got)
	}
}

func TestLoadErrorsOnlyFailPackagesWithOurDeclarations(t *testing.T) {
	files := func() map[string]string {
		return map[string]string{
			"views/card.templc": fmt.Sprintf(cardTempl, "Props"),
			"views/props.go":    "package views\ntype Props struct{}\n",
			"broken/broken.go":  "package broken\n\nvar X int = \"s\"\n",
		}
	}
	if _, err := runModuleApp(t, files()); err != nil {
		t.Fatalf("an unrelated broken package must not fail the run: %v", err)
	}
	f := files()
	f["cells/cells.go"] = "package cells\n\nimport \"github.com/nkapatos/templatic/live\"\n\nvar _ = live.NewCell\n\nvar Y int = \"s\"\n"
	_, err := runModuleApp(t, f)
	if err == nil || !strings.Contains(err.Error(), "package example.test/app/cells") {
		t.Fatalf("errors in a package using live must be reported: %v", err)
	}
}

func TestCommandInputJSONv2CannotDecodeFails(t *testing.T) {
	dir := t.TempDir()
	testapp.WriteModule(t, dir, "example.test/app")
	writeFiles(t, dir, map[string]string{
		"todo/todo.go": `package todo

import (
	"time"

	"github.com/nkapatos/templatic/live"
)

type Snooze struct {
	For time.Duration ` + "`json:\"for\"`" + `
}

var S = live.NewCommand[Snooze]("todo.snooze")
`,
	})
	err := writeCommandsTS(Options{Root: dir}, mustLoad(t, dir))
	if err == nil || !strings.Contains(err.Error(), "todo.snooze") || !strings.Contains(err.Error(), "field for: time.Duration") {
		t.Fatalf("want a build error naming the command and field, got %v", err)
	}
}
