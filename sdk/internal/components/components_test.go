package components_test

import (
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk/internal/components"
)

// hasLine says whether some line of out, with its spacing collapsed, contains want.
func hasLine(out []byte, want string) bool {
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(strings.Join(strings.Fields(line), " "), want) {
			return true
		}
	}
	return false
}

// Generate builds the typed builders: fields by kind, docs for required and enum props, and the
// item struct of an items prop.
func TestGenerate(t *testing.T) {
	schema := []byte(`{
		"components": {
			"Widget": {
				"props": {
					"badge": {"kind": "node"},
					"children": {"kind": "nodes"},
					"framed": {"kind": "bool", "default": true},
					"items": {
						"kind": "items",
						"shape": {
							"label": {"kind": "words", "required": true},
							"value": {"kind": "string"}
						}
					},
					"level": {"kind": "enum", "required": true, "values": [1, 2, 3]},
					"onPress": {"kind": "target"},
					"title": {"kind": "words", "required": true}
				}
			}
		}
	}`)
	out, err := components.Generate(schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"type Widget struct {",
		"// Required.",
		"// One of 1, 2, 3.",
		"Title Words",
		"Level int",
		"Badge Element",
		"Children []Element",
		"OnPress Target",
		"// Default true; nil leaves the default.",
		"Framed *bool",
		"Items []WidgetItem",
		"if c.Framed != nil {",
		`props["framed"] = c.Framed`,
		"type WidgetItem struct {",
		"Label Words",
		"Value string",
		"func (Widget) pluginNode() {}",
		"func (c Widget) MarshalJSON() ([]byte, error) {",
		"func (c WidgetItem) MarshalJSON() ([]byte, error) {",
	} {
		if !hasLine(out, want) {
			t.Errorf("the generated output has no line containing %q", want)
		}
	}
}

// Table is the guide's component table: sorted components, sorted props, "required" after the
// kind, and "; a form field" for a field.
func TestTable(t *testing.T) {
	schema := []byte(`{
		"components": {
			"TextField": {
				"field": "text",
				"props": {
					"label": {"kind": "words", "required": true},
					"name": {"kind": "string", "required": true},
					"required": {"kind": "bool"}
				}
			},
			"Badge": {
				"props": {
					"children": {"kind": "words", "required": true},
					"stale": {"kind": "bool"}
				}
			}
		}
	}`)
	got, err := components.Table(schema)
	if err != nil {
		t.Fatal(err)
	}
	want := "| Component | Props |\n" +
		"|---|---|\n" +
		"| `sdk.Badge` | `Children` (words required), `Stale` (bool) |\n" +
		"| `sdk.TextField` | `Label` (words required), `Name` (string required), `Required` (bool); a form field |\n"
	if got != want {
		t.Errorf("Table =\n%s\nwant:\n%s", got, want)
	}
}

// A generated item name that collides with another generated name is an error naming both.
func TestGenerateCollision(t *testing.T) {
	schema := []byte(`{
		"components": {
			"Widget": {
				"props": {
					"items": {"kind": "items", "shape": {"label": {"kind": "words"}}}
				}
			},
			"WidgetItem": {
				"props": {
					"title": {"kind": "words"}
				}
			}
		}
	}`)
	_, err := components.Generate(schema)
	if err == nil {
		t.Fatal("Generate: no error for a colliding item name")
	}
	for _, want := range []string{"WidgetItem", "Widget.items", "component WidgetItem"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error %q does not name %q", err, want)
		}
	}
}
