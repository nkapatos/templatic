package main

import (
	"log"

	"github.com/nkapatos/templatic/generate"
)

func main() {
	if err := generate.Build(generate.BuildOptions{Root: "."}); err != nil {
		log.Fatal(err)
	}
}
