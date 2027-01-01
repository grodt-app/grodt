package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed components.json
var componentsJSON []byte

// ComponentSpec is one component of the schema (components.json): its field kind, "" for none, and its props by name.
type ComponentSpec struct {
	Field string
	Props map[string]PropSpec
}

// PropSpec is one prop of a component: its kind, whether it is required, its default (a bool prop's, when the
// component defaults it to true), its enum values (strings or float64, as JSON gives them) and, for an item or
// items, its shape by key.
type PropSpec struct {
	Kind     string
	Required bool
	Default  bool
	Values   []any
	Shape    map[string]PropSpec
}

var (
	schemaComponents map[string]ComponentSpec
	schemaIcons      map[string]bool
)

func init() {
	var parsed struct {
		Icons      []string `json:"icons"`
		Components map[string]struct {
			Field string              `json:"field"`
			Props map[string]propJSON `json:"props"`
		} `json:"components"`
	}
	if err := json.Unmarshal(componentsJSON, &parsed); err != nil {
		panic(fmt.Sprintf("sdk/ui: the embedded components.json does not parse: %v", err))
	}
	schemaIcons = map[string]bool{}
	for _, icon := range parsed.Icons {
		schemaIcons[icon] = true
	}
	schemaComponents = make(map[string]ComponentSpec, len(parsed.Components))
	for name, c := range parsed.Components {
		props := make(map[string]PropSpec, len(c.Props))
		for prop, p := range c.Props {
			props[prop] = p.spec()
		}
		schemaComponents[name] = ComponentSpec{Field: c.Field, Props: props}
	}
}

// propJSON is a prop or a shape entry of components.json, as parsed.
type propJSON struct {
	Kind     string              `json:"kind"`
	Required bool                `json:"required"`
	Default  bool                `json:"default"`
	Values   []any               `json:"values"`
	Shape    map[string]propJSON `json:"shape"`
}

func (p propJSON) spec() PropSpec {
	var shape map[string]PropSpec
	if len(p.Shape) > 0 {
		shape = make(map[string]PropSpec, len(p.Shape))
		for key, s := range p.Shape {
			shape[key] = s.spec()
		}
	}
	return PropSpec{Kind: p.Kind, Required: p.Required, Default: p.Default, Values: p.Values, Shape: shape}
}

// Component returns the spec of the component name, and whether the schema has it.
func Component(name string) (ComponentSpec, bool) {
	spec, ok := schemaComponents[name]
	return spec, ok
}
