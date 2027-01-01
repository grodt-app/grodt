package server

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/strict"
	"github.com/grodt-app/grodt/sdk/ui"
)

// TestWriteValues is a unit test of writeValues on a tree read by ui.ReadView: every value inside every words
// prop, at any depth, gets its text in the formatter's format.
func TestWriteValues(t *testing.T) {
	f := format.For("en")
	cases := []struct {
		name        string
		json        string
		check       func(t *testing.T, tree *ui.ReadTree)
		wantPath    string
		wantMessage string
	}{
		{
			name: "money in a Text node's words",
			json: `{"nodes":[{"type":"Text","props":{"children":[{"text":"Tax "},{"amount":"48364","currency":"HUF"}]}}]}`,
			check: func(t *testing.T, tree *ui.ReadTree) {
				words := tree.Nodes[0].Props["children"].(sdk.Words)
				if words[0].Text == nil || *words[0].Text != "Tax " {
					t.Errorf("the text part is %+v, want %q", words[0], "Tax ")
				}
				want := f.Money(decimal.RequireFromString("48364"), "HUF")
				if words[1].Text == nil || *words[1].Text != want {
					t.Errorf("the money part's text is %+v, want %q", words[1], want)
				}
			},
		},
		{
			name: "a List item's title and badge",
			json: `{"nodes":[{"type":"List","props":{"items":[{"title":[{"date":"2026-12-01"}],"badge":{"type":"Badge","props":{"children":[{"amount":"10","currency":"EUR"}]}}}]}}]}`,
			check: func(t *testing.T, tree *ui.ReadTree) {
				items := tree.Nodes[0].Props["items"].([]map[string]any)
				title := items[0]["title"].(sdk.Words)
				if title[0].Text == nil || *title[0].Text != f.Date("2026-12-01") {
					t.Errorf("the title's text is %+v, want %q", title[0], f.Date("2026-12-01"))
				}
				badge := items[0]["badge"].(sdk.Node)
				words := badge.Props["children"].(sdk.Words)
				want := f.Money(decimal.RequireFromString("10"), "EUR")
				if words[0].Text == nil || *words[0].Text != want {
					t.Errorf("the badge's text is %+v, want %q", words[0], want)
				}
			},
		},
		{
			name: "a value nested in a Section, a Card and a Text",
			json: `{"nodes":[{"type":"Section","props":{"children":[{"type":"Card","props":{"children":[{"type":"Text","props":{"children":[{"amount":"42","currency":"EUR"}]}}]}}]}}]}`,
			check: func(t *testing.T, tree *ui.ReadTree) {
				card := tree.Nodes[0].Props["children"].([]sdk.Node)[0]
				text := card.Props["children"].([]sdk.Node)[0]
				words := text.Props["children"].(sdk.Words)
				want := f.Money(decimal.RequireFromString("42"), "EUR")
				if words[0].Text == nil || *words[0].Text != want {
					t.Errorf("the nested value's text is %+v, want %q", words[0], want)
				}
			},
		},
		{
			name:        "a currency Grodt does not support",
			json:        `{"nodes":[{"type":"Text","props":{"children":[{"amount":"1","currency":"XXX"}]}}]}`,
			wantPath:    "nodes.0.props.children.0.currency",
			wantMessage: "must be a currency Grodt supports",
		},
		{
			name: "a value whose text is given",
			json: `{"nodes":[{"type":"Text","props":{"children":[{"text":"Given"}]}}]}`,
			check: func(t *testing.T, tree *ui.ReadTree) {
				words := tree.Nodes[0].Props["children"].(sdk.Words)
				if words[0].Text == nil || *words[0].Text != "Given" {
					t.Errorf("the given text is %+v, want %q", words[0], "Given")
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tree, err := ui.ReadView([]byte(c.json))
			if err != nil {
				t.Fatalf("ReadView: %v", err)
			}
			err = writeValues(tree, f)
			if c.wantPath != "" {
				var de *strict.DecodeError
				if !errors.As(err, &de) {
					t.Fatalf("writeValues = %v, want a DecodeError at %s", err, c.wantPath)
				}
				if de.Path != c.wantPath || de.Message != c.wantMessage {
					t.Errorf("writeValues = %s: %s, want %s: %s", de.Path, de.Message, c.wantPath, c.wantMessage)
				}
				return
			}
			if err != nil {
				t.Fatalf("writeValues: %v", err)
			}
			if c.check != nil {
				c.check(t, tree)
			}
		})
	}
}
