package sdk_test

import (
	"encoding/json"
	"testing"

	"github.com/grodt-app/grodt/sdk"
)

// A Node marshals as {"type": …, "props": …}, its words as the values' JSON.
func TestNodeMarshals(t *testing.T) {
	for _, c := range []struct {
		name string
		node sdk.Node
		want string
	}{
		{"words", sdk.Node{Type: "Badge", Props: map[string]any{"children": sdk.W("Plugin")}},
			`{"type":"Badge","props":{"children":[{"text":"Plugin"}]}}`},
		{"nil props", sdk.Node{Type: "Badge"}, `{"type":"Badge","props":{}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(c.node)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != c.want {
				t.Errorf("the node = %s, want %s", b, c.want)
			}
		})
	}
	if b, err := json.Marshal(sdk.W("Plugin")); err != nil || string(b) != `[{"text":"Plugin"}]` {
		t.Errorf("W(Plugin) = %s, %v; want [{\"text\":\"Plugin\"}]", b, err)
	}
}

// InSheet and Confirm set their fields on a copy, and leave the original unchanged.
func TestTargetSheetAndConfirm(t *testing.T) {
	base := sdk.ViewTarget("catalog", nil)
	sheet := base.InSheet("Details")
	if base.Sheet != nil || sheet.Sheet == nil || *sheet.Sheet != "Details" {
		t.Errorf("InSheet: base sheet %v, copy sheet %v", base.Sheet, sheet.Sheet)
	}
	act := sdk.ActionTarget("buy", nil)
	confirmed := act.Confirm("Buy?", "At par.", "Buy")
	if act.Confirmation != nil || confirmed.Confirmation == nil ||
		*confirmed.Confirmation != (sdk.Confirmation{Title: "Buy?", Line: "At par.", Label: "Buy"}) {
		t.Errorf("Confirm: base %+v, copy %+v", act.Confirmation, confirmed.Confirmation)
	}
	if !(sdk.Target{}).IsZero() || base.IsZero() || act.IsZero() {
		t.Errorf("IsZero: empty %v, view %v, action %v; want true, false, false",
			(sdk.Target{}).IsZero(), base.IsZero(), act.IsZero())
	}
}
