package ui_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/grodt-app/grodt/sdk/ui"
)

func TestComponentSection(t *testing.T) {
	spec, ok := ui.Component("Section")
	if !ok {
		t.Fatal("Component(Section) is not found")
	}
	title, ok := spec.Props["title"]
	if !ok || title.Kind != "words" {
		t.Errorf("Section's title = %+v, want kind words", title)
	}
	if _, ok := ui.Component("Pill"); ok {
		t.Error("Component(Pill) is found, want not found")
	}
}

func TestEveryEnumHasValues(t *testing.T) {
	b, err := os.ReadFile("components.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Components map[string]struct {
			Props map[string]struct {
				Kind string `json:"kind"`
			} `json:"props"`
		} `json:"components"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	for name, c := range file.Components {
		spec, ok := ui.Component(name)
		if !ok {
			t.Errorf("Component(%s) is not found", name)
			continue
		}
		for prop, p := range c.Props {
			if p.Kind == "enum" && len(spec.Props[prop].Values) == 0 {
				t.Errorf("%s's %s is an enum without values", name, prop)
			}
		}
	}
}
