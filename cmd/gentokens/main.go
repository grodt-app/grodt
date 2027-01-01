// Command gentokens writes PiggyBank's design tokens, generated from DESIGN.md's frontmatter.
// Run it from the repository root with `make tokens`.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/grodt-app/grodt/internal/designtokens"
)

func main() {
	design, err := os.ReadFile(designtokens.Source)
	if err != nil {
		log.Fatal(err)
	}
	css, ts, err := designtokens.Generate(design)
	if err != nil {
		log.Fatal(err)
	}
	for _, file := range []struct{ path, body string }{
		{designtokens.CSSFile, css},
		{designtokens.TSFile, ts},
	} {
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(file.path, []byte(file.body), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
