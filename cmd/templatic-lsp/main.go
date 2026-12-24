// Command templatic-lsp is templatic's language server for .templc and .templ files.
package main

import (
	"log"
	"os"

	"github.com/nkapatos/templatic/internal/lsp"
)

func main() {
	if err := lsp.Run(os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}
