package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplcCanUsePlainTemplComponent(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	page := filepath.Join(opts.Root, "widgets", "page.templc")
	body := `package widgets

import "github.com/nkapatos/templatic"

templc Page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</head>
	<body>@Plain("plain from templ")</body></html>
}
`
	if err := os.WriteFile(page, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(opts.Root, "main.go")
	if err := os.WriteFile(main, []byte(`package main

import (
	"net/http"
	"github.com/a-h/templ"
	"testdata.example/templatic-app/widgets"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", templ.Handler(widgets.Page()))
	_ = mux
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	plainGo := read(t, filepath.Join(opts.Root, "widgets", "plain_templ.go"))
	if !strings.Contains(plainGo, `"github.com/nkapatos/templatic/templ"`) || strings.Contains(plainGo, `"github.com/a-h/templ"`) {
		t.Fatalf("plain .templ generated Go must use templatic's templ facade:\n%s", plainGo)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, "widgets", "page_templc.go")); err != nil {
		t.Fatalf(".templc output missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, "widgets", "plain_tc.go")); !os.IsNotExist(err) {
		t.Fatalf("plain .templ must not get templatic glue: %v", err)
	}
	gen := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	if !strings.Contains(gen, "Plain(&#34;plain from templ&#34;)") && !strings.Contains(gen, "Plain(\"plain from templ\")") {
		t.Fatalf("page does not compose the plain templ component:\n%s", gen)
	}
}

func TestPlainTemplRejectsTemplaticSyntax(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	plain := filepath.Join(opts.Root, "widgets", "bad.templ")
	body := `package widgets

//templatic:island tag=x-card props=CardProps
templ Bad() {
	<div>bad</div>
}
`
	if err := os.WriteFile(plain, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "belong in .templc files") {
		t.Fatalf("plain .templ with pragma error = %v", err)
	}
	body = `package widgets

templ Bad() {
	<button on:click="go">go</button>
}
`
	if err := os.WriteFile(plain, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err == nil || !strings.Contains(err.Error(), "belongs in a .templc file") {
		t.Fatalf("plain .templ with directive error = %v", err)
	}
}

func TestTemplcFileAcceptsPlainTemplDeclarations(t *testing.T) {
	opts := testAppOpts(t)
	for _, f := range []string{"card.templc", "chart.templc", "regions.templc", "cells.go"} {
		_ = os.Remove(filepath.Join(opts.Root, "widgets", f))
	}
	page := filepath.Join(opts.Root, "widgets", "page.templc")
	body := `package widgets

import "github.com/nkapatos/templatic"

templc Page() {
	<!DOCTYPE html><html><head>@templatic.Head(templatic.HeadOptions{Assets: "/_templatic"})@templatic.Boot(templatic.BootOptions{Assets: "/_templatic"})</head>
	<body>@Thing()</body></html>
}

templ Thing() {
	<p>plain templ declaration in templc</p>
}
`
	if err := os.WriteFile(page, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	gen := read(t, filepath.Join(opts.Root, "widgets", "page_templc.go"))
	if !strings.Contains(gen, "plain templ declaration in templc") {
		t.Fatalf("plain templ declaration missing: %s", gen)
	}
}
