// Command gentypes writes the web app's TypeScript types, generated from the Go types in internal/api.
// Run it from the repository root with `make types`.
package main

import (
	"log"
	"os"

	"github.com/grodt-app/grodt/internal/api"
)

func main() {
	if err := os.WriteFile(api.TypeScriptFile, []byte(api.TypeScript()), 0o644); err != nil {
		log.Fatal(err)
	}
}
