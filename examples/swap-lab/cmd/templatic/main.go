// Command templatic runs templatic's CLI with the example's page-module
// generator plugin registered, the way an app with plugins builds its own
// binary around the cli package.
package main

import (
	"os"

	"github.com/nkapatos/templatic/cli"

	"examples/swap-lab/internal/pagegen"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr, cli.With(pagegen.New())))
}
