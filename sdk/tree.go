package sdk

import "encoding/json"

// View is what a view handler returns: its nodes, in order.
type View struct {
	Nodes []Element `json:"nodes"`
}

// Element is one node of a view: Node, or one of the typed components (sdk.Section, sdk.List, …). In JSON,
// {"type": component, "props": {…}}.
type Element interface {
	pluginNode()
}

// Node is any component of the schema by name, with its props as JSON values: Words, string, bool, int,
// Element, []Element, Target, []Option, map[string]any (an item) or []map[string]any (items). It builds a
// component the plugin's SDK has no typed builder for yet.
type Node struct {
	Type  string         `json:"type"`
	Props map[string]any `json:"props"`
}

func (Node) pluginNode() {}

// MarshalJSON writes {"type": T, "props": P}, with P {} when Props is nil.
func (n Node) MarshalJSON() ([]byte, error) {
	props := n.Props
	if props == nil {
		props = map[string]any{}
	}
	return json.Marshal(struct {
		Type  string         `json:"type"`
		Props map[string]any `json:"props"`
	}{Type: n.Type, Props: props})
}

// Words is text made of parts, each words (TextValue) or a typed value the core writes in the user's format:
// sdk.Words{sdk.TextValue("Tax "), sdk.MoneyValue(tax, "HUF")}.
type Words []Value

// W is s as words: one TextValue.
func W(s string) Words { return Words{TextValue(s)} }

// Ptr returns a pointer to v: for a *bool prop whose default is true, such as Section's Framed, sdk.Ptr(false) sends
// false, while nil leaves the default.
func Ptr[T any](v T) *T { return &v }

// Confirmation asks the user before an action runs: Title and Label shown, Line between them when there is one.
type Confirmation struct {
	Title string `json:"title"`
	Line  string `json:"line,omitempty"`
	Label string `json:"label"`
}

// InSheet returns a copy of t that opens its view in a sheet with this title.
func (t Target) InSheet(title string) Target {
	t.Sheet = &title
	return t
}

// Confirm returns a copy of t that asks first, with title, line and label.
func (t Target) Confirm(title, line, label string) Target {
	t.Confirmation = &Confirmation{Title: title, Line: line, Label: label}
	return t
}

// IsZero says whether t names no view and no action.
func (t Target) IsZero() bool { return t.View == nil && t.Action == nil }

// Option is an option of a select field: the Value sent, and the Label shown.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
