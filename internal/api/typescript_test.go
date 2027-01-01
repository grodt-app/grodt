package api_test

import (
	"os"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
)

func TestTheGeneratedTypeScriptIsUpToDate(t *testing.T) {
	got, err := os.ReadFile("../../" + api.TypeScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != api.TypeScript() {
		t.Fatalf("%s is out of date with the Go types in internal/api: run `make types`", api.TypeScriptFile)
	}
}
