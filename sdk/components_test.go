package sdk_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/internal/components"
	"github.com/grodt-app/grodt/sdk/ui"
)

// components.gen.go is Generate(ui/components.json), as make components writes it.
func TestComponentsGeneratedIsCurrent(t *testing.T) {
	schema, err := os.ReadFile("ui/components.json")
	if err != nil {
		t.Fatal(err)
	}
	want, err := components.Generate(schema)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("components.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("sdk/components.gen.go is stale: run make components")
	}
}

// A typed Section marshals as its Node does, reads back through ui.ReadView, and holds no key
// for a prop that was not set.
func TestTypedSectionMarshalsAndReads(t *testing.T) {
	b, err := json.Marshal(sdk.Section{Title: sdk.W("2025"), Badge: sdk.Badge{Children: sdk.W("Three-year period")},
		Children: []sdk.Element{sdk.List{Items: []sdk.ListItem{{Title: sdk.W("IBKR"), OnPress: sdk.ViewTarget("panel", map[string]string{"accountId": "a"})}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ui.ReadView([]byte(`{"nodes":[` + string(b) + `]}`)); err != nil {
		t.Fatalf("ui.ReadView: %v", err)
	}

	var root map[string]any
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatal(err)
	}
	props := root["props"].(map[string]any)
	for _, key := range []string{"title", "badge", "children"} {
		if _, ok := props[key]; !ok {
			t.Errorf("the Section has no %q key", key)
		}
	}
	for _, key := range []string{"actions", "emptyLine", "framed", "label", "state"} {
		if _, ok := props[key]; ok {
			t.Errorf("the Section has a %q key for an unset prop", key)
		}
	}
	badgeProps := props["badge"].(map[string]any)["props"].(map[string]any)
	if _, ok := badgeProps["stale"]; ok {
		t.Errorf("the Badge has a \"stale\" key for an unset prop")
	}
	listProps := props["children"].([]any)[0].(map[string]any)["props"].(map[string]any)
	item := listProps["items"].([]any)[0].(map[string]any)
	for _, key := range []string{"avatar", "badge", "detail", "label", "muted", "note", "value", "wrap"} {
		if _, ok := item[key]; ok {
			t.Errorf("the List item has a %q key for an unset prop", key)
		}
	}
}

// A Section framed false (its default is true) marshals with "framed":false and reads back.
func TestSectionFramedFalseMarshalsAndReads(t *testing.T) {
	b, err := json.Marshal(sdk.Section{Framed: sdk.Ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"framed":false`) {
		t.Errorf("the Section = %s, want it to hold \"framed\":false", b)
	}
	tree, err := ui.ReadView([]byte(`{"nodes":[` + string(b) + `]}`))
	if err != nil {
		t.Fatalf("ui.ReadView: %v", err)
	}
	if got := tree.Nodes[0].Props["framed"]; got != false {
		t.Errorf("the read framed = %#v, want false", got)
	}
}

// A typed component and the same Node marshal to the same JSON.
func TestTypedAndNodeMarshalEqual(t *testing.T) {
	typed, err := json.Marshal(sdk.Heading{Children: sdk.W("Hello"), Level: 2})
	if err != nil {
		t.Fatal(err)
	}
	node, err := json.Marshal(sdk.Node{Type: "Heading", Props: map[string]any{"children": sdk.W("Hello"), "level": 2}})
	if err != nil {
		t.Fatal(err)
	}
	if string(typed) != string(node) {
		t.Errorf("the typed Heading = %s, the Node = %s", typed, node)
	}
}
