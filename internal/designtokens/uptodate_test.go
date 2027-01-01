package designtokens_test

import (
	"os"
	"testing"

	"github.com/grodt-app/grodt/internal/designtokens"
)

func TestTheTokensAreUpToDate(t *testing.T) {
	design, err := os.ReadFile("../../" + designtokens.Source)
	if err != nil {
		t.Fatal(err)
	}
	css, ts, err := designtokens.Generate(design)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct{ path, want string }{
		{designtokens.CSSFile, css},
		{designtokens.TSFile, ts},
	} {
		got, err := os.ReadFile("../../" + file.path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != file.want {
			t.Fatalf("%s is out of date with DESIGN.md's frontmatter: run `make tokens`", file.path)
		}
	}
}
