package ui_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/strict"
	"github.com/grodt-app/grodt/sdk/ui"
)

const sectionView = `{"nodes":[{"type":"Section","props":{"title":[{"text":"Notes"}],"badge":{"type":"Badge","props":{"children":[{"text":"Plugin"}]}},"children":[{"type":"List","props":{"items":[{"title":[{"text":"AAA"}],"onPress":{"view":"detail","params":{"id":"a1"}}},{"title":[{"text":"BBB"}],"onPress":{"view":"detail"}}]}}]}}]}`

// formWithTextFields is a view of one Form holding n TextFields named f0, f1, …
func formWithTextFields(n int) string {
	var b strings.Builder
	b.WriteString(`{"nodes":[{"type":"Form","props":{"children":[`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"type":"TextField","props":{"name":"f` + strconv.Itoa(i) + `","label":[{"text":"F"}]}}`)
	}
	b.WriteString(`]}}]}`)
	return b.String()
}

func TestReadViewAccepts(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"empty", `{"nodes":[]}`},
		{"section with a list", sectionView},
		{"page header with a menu", `{"nodes":[{"type":"PageHeader","props":{"title":[{"text":"Home"}],"menu":[{"label":[{"text":"Buy"}],"onSelect":{"action":"buy","confirm":{"title":"Buy?","line":"At par.","label":"Buy"}}}]}}]}`},
		{"a form", `{"nodes":[{"type":"Form","props":{"onSubmit":{"action":"save"},"children":[{"type":"TextField","props":{"name":"note","label":[{"text":"Note"}]}},{"type":"MoneyField","props":{"name":"amount","label":[{"text":"Amount"}]}},{"type":"AccountField","props":{"name":"accountId","label":[{"text":"Account"}]}}]}}]}`},
		{"a heading", `{"nodes":[{"type":"Heading","props":{"level":2,"children":[{"text":"Hi"}]}}]}`},
		{"a sheet target", `{"nodes":[{"type":"Button","props":{"children":[{"text":"Open"}],"onPress":{"view":"detail","sheet":"Details"}}}]}`},
		{"20 fields", formWithTextFields(20)},
		{"a date field with a starting date", `{"nodes":[{"type":"Form","props":{"children":[{"type":"DateField","props":{"name":"boughtOn","label":[{"text":"Bought on"}],"defaultValue":"2026-12-31"}}]}}]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := ui.ReadView([]byte(c.body)); err != nil {
				t.Errorf("the core refuses %s: %v", c.body, err)
			}
		})
	}
}

func TestReadViewRefusesTree(t *testing.T) {
	longValue := strings.Repeat("a", 501)
	for _, c := range []struct{ name, body, path, message string }{
		{"unknown component", `{"nodes":[{"type":"Pill","props":{}}]}`, "nodes.0.type", `unknown component "Pill"`},
		{"unknown prop", `{"nodes":[{"type":"Section","props":{"bogus":true}}]}`, "nodes.0.props.bogus", "is not a prop of Section"},
		{"missing items", `{"nodes":[{"type":"List","props":{}}]}`, "nodes.0.props.items", "is required"},
		{"heading level 4", `{"nodes":[{"type":"Heading","props":{"level":4,"children":[{"text":"Hi"}]}}]}`, "nodes.0.props.level", "must be one of 1, 2, 3"},
		{"text children a string", `{"nodes":[{"type":"Text","props":{"children":"hi"}}]}`, "nodes.0.props.children", "must be words: a list of at least one value"},
		{"words empty", `{"nodes":[{"type":"Text","props":{"children":[]}}]}`, "nodes.0.props.children", "must be words: a list of at least one value"},
		{"a value of two kinds", `{"nodes":[{"type":"Text","props":{"children":[{"text":"x","amount":"1","currency":"HUF"}]}}]}`, "nodes.0.props.children.0", `must hold exactly one of "text", "amount" with "currency", "date", "ratio" or "number"`},
		{"a date in month 13", `{"nodes":[{"type":"Text","props":{"children":[{"date":"2026-13-01"}]}}]}`, "nodes.0.props.children.0.date", "must be a date, YYYY-MM-DD"},
		{"an amount as a number", `{"nodes":[{"type":"Text","props":{"children":[{"amount":12.5,"currency":"HUF"}]}}]}`, "nodes.0.props.children.0.amount", `must be a decimal string, such as "12.50"`},
		{"an amount of 21 digits", `{"nodes":[{"type":"Text","props":{"children":[{"amount":"123456789012345678901","currency":"HUF"}]}}]}`, "nodes.0.props.children.0.amount", "must have at most 20 digits before the decimal point"},
		{"an amount with 9 decimals", `{"nodes":[{"type":"Text","props":{"children":[{"amount":"1.123456789","currency":"HUF"}]}}]}`, "nodes.0.props.children.0.amount", "must have at most 8 decimals"},
		{"currency huf", `{"nodes":[{"type":"Text","props":{"children":[{"amount":"1","currency":"huf"}]}}]}`, "nodes.0.props.children.0.currency", `must be a currency code of three capital letters, such as "HUF"`},
		{"an amount without a currency", `{"nodes":[{"type":"Text","props":{"children":[{"amount":"1"}]}}]}`, "nodes.0.props.children.0.currency", `is required with "amount"`},
		{"icon name nope", `{"nodes":[{"type":"Icon","props":{"name":"nope"}}]}`, "nodes.0.props.name", "must be an icon of Grodt's"},
		{"a target of both", `{"nodes":[{"type":"Button","props":{"children":[{"text":"Buy"}],"onPress":{"view":"a","action":"b"}}}]}`, "nodes.0.props.onPress", `must hold exactly one of "view" or "action"`},
		{"sheet on an action", `{"nodes":[{"type":"Button","props":{"children":[{"text":"Buy"}],"onPress":{"action":"buy","sheet":"Details"}}}]}`, "nodes.0.props.onPress.sheet", "must be on a view target, not an action"},
		{"confirm on a view", `{"nodes":[{"type":"Button","props":{"children":[{"text":"Open"}],"onPress":{"view":"detail","confirm":{"title":"Go?","label":"Go"}}}}]}`, "nodes.0.props.onPress.confirm", "must be on an action target, not a view"},
		{"confirm without label", `{"nodes":[{"type":"Button","props":{"children":[{"text":"Buy"}],"onPress":{"action":"buy","confirm":{"title":"Buy?"}}}}]}`, "nodes.0.props.onPress.confirm.label", "is required"},
		{"a param key Bad", `{"nodes":[{"type":"List","props":{"items":[{"title":[{"text":"AAA"}],"onPress":{"view":"detail","params":{"Bad":"1"}}}]}}]}`, "nodes.0.props.items.0.onPress.params.Bad", "must be a key matching ^[a-z][a-zA-Z0-9]{0,47}$"},
		{"a menu param value of 501 characters", `{"nodes":[{"type":"PageHeader","props":{"title":[{"text":"Home"}],"menu":[{"label":[{"text":"Buy"}],"onSelect":{"action":"buy","params":{"k":"` + longValue + `"}}}]}}]}`, "nodes.0.props.menu.0.onSelect.params.k", "must be at most 500 characters"},
		{"options repeated", `{"nodes":[{"type":"Form","props":{"children":[{"type":"SelectField","props":{"name":"currency","label":[{"text":"Currency"}],"options":[{"value":"EUR","label":"Euro"},{"value":"EUR","label":"Euro again"}]}}]}}]}`, "nodes.0.props.children.0.props.options.1.value", `must not repeat the value "EUR"`},
		{"field outside a form", `{"nodes":[{"type":"TextField","props":{"name":"note","label":[{"text":"Note"}]}}]}`, "nodes.0", "must be inside a Form"},
		{"two fields named a", `{"nodes":[{"type":"Form","props":{"children":[{"type":"TextField","props":{"name":"a","label":[{"text":"A"}]}},{"type":"TextField","props":{"name":"a","label":[{"text":"B"}]}}]}}]}`, "nodes.0.props.children.1.props.name", "must not be the name of another field of the view"},
		{"two forms with a field named note", `{"nodes":[{"type":"Form","props":{"children":[{"type":"TextField","props":{"name":"note","label":[{"text":"Note"}]}}]}},{"type":"Form","props":{"children":[{"type":"TextField","props":{"name":"note","label":[{"text":"Note again"}]}}]}}]}`, "nodes.1.props.children.0.props.name", "must not be the name of another field of the view"},
		{"21 fields", formWithTextFields(21), "nodes.0.props.children.20.props.name", "must make the view's fields at most 20, not 21"},
		{"a defaultValue of 501 characters", `{"nodes":[{"type":"Form","props":{"children":[{"type":"TextField","props":{"name":"note","label":[{"text":"Note"}],"defaultValue":"` + longValue + `"}}]}}]}`, "nodes.0.props.children.0.props.defaultValue", "must be at most 500 characters"},
		{"a date defaultValue not a date", `{"nodes":[{"type":"Form","props":{"children":[{"type":"DateField","props":{"name":"boughtOn","label":[{"text":"Bought on"}],"defaultValue":"31/12/2026"}}]}}]}`, "nodes.0.props.children.0.props.defaultValue", "must be a date, YYYY-MM-DD"},
		{"a date max not a date", `{"nodes":[{"type":"Form","props":{"children":[{"type":"DateField","props":{"name":"boughtOn","label":[{"text":"Bought on"}],"max":"soon"}}]}}]}`, "nodes.0.props.children.0.props.max", "must be a date, YYYY-MM-DD"},
		{"a money defaultValue not a decimal", `{"nodes":[{"type":"Form","props":{"children":[{"type":"MoneyField","props":{"name":"amount","label":[{"text":"Amount"}],"defaultValue":"abc"}}]}}]}`, "nodes.0.props.children.0.props.defaultValue", "must be a decimal, such as 1234.5"},
		{"a segmented value not an option", `{"nodes":[{"type":"Form","props":{"children":[{"type":"SegmentedControl","props":{"name":"mode","legend":[{"text":"Mode"}],"options":[{"value":"a","label":"A"},{"value":"b","label":"B"}],"value":"x"}}]}}]}`, "nodes.0.props.children.0.props.value", "must be the value of one of the options"},
		{"account field named foo", `{"nodes":[{"type":"Form","props":{"children":[{"type":"AccountField","props":{"name":"foo","label":[{"text":"Account"}]}}]}}]}`, "nodes.0.props.children.0.props.name", `must be "accountId" or end in "AccountId"`},
		{"text field named accountId", `{"nodes":[{"type":"Form","props":{"children":[{"type":"TextField","props":{"name":"accountId","label":[{"text":"Account"}]}}]}}]}`, "nodes.0.props.children.0.props.name", `is an account field's name: "accountId" or one ending in "AccountId"`},
		{"page header second", `{"nodes":[{"type":"Text","props":{"children":[{"text":"Hi"}]}},{"type":"PageHeader","props":{"title":[{"text":"Home"}]}}]}`, "nodes.1", "must be the first node of the view"},
		{"page header in a card", `{"nodes":[{"type":"Card","props":{"children":[{"type":"PageHeader","props":{"title":[{"text":"Home"}]}}]}}]}`, "nodes.0.props.children.0", "must be the first node of the view"},
		{"unknown key in a node", `{"nodes":[{"type":"Badge","props":{},"x":1}]}`, "nodes.0.x", "is not a field"},
		{"type given twice", `{"nodes":[{"type":"Text","type":"Text","props":{"children":[{"text":"Hi"}]}}]}`, "nodes.0.type", "is given twice"},
		{"nested in an item", `{"nodes":[{"type":"List","props":{"items":[{"title":[{"text":"AAA"}]},{"title":"BBB"}]}}]}`, "nodes.0.props.items.1.title", "must be words: a list of at least one value"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ui.ReadView([]byte(c.body))
			var de *strict.DecodeError
			if !errors.As(err, &de) || de.Path != c.path || de.Message != c.message {
				t.Fatalf("got %v, want %s: %s", err, c.path, c.message)
			}
		})
	}
}

func TestReadViewCanonicalValues(t *testing.T) {
	tree, err := ui.ReadView([]byte(`{"nodes":[{"type":"Heading","props":{"level":2,"children":[{"text":"Hi"}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if level, ok := tree.Nodes[0].Props["level"].(int); !ok || level != 2 {
		t.Errorf("the heading's level = %#v, want int 2", tree.Nodes[0].Props["level"])
	}
	tree, err = ui.ReadView([]byte(sectionView))
	if err != nil {
		t.Fatal(err)
	}
	section := tree.Nodes[0]
	children, ok := section.Props["children"].([]sdk.Node)
	if !ok || len(children) != 1 {
		t.Fatalf("the section's children = %#v", section.Props["children"])
	}
	items, ok := children[0].Props["items"].([]map[string]any)
	if !ok || len(items) != 2 {
		t.Fatalf("the list's items = %#v", children[0].Props["items"])
	}
	target, ok := items[0]["onPress"].(sdk.Target)
	if !ok || target.View == nil || *target.View != "detail" {
		t.Errorf("the item's onPress = %#v, want a view target detail", items[0]["onPress"])
	}
}

func TestReadViewMarshalsBack(t *testing.T) {
	tree, err := ui.ReadView([]byte(sectionView))
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(struct {
		Nodes []sdk.Node `json:"nodes"`
	}{Nodes: tree.Nodes})
	if err != nil {
		t.Fatal(err)
	}
	parsed := func(b []byte) any {
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got, want := parsed(out), parsed([]byte(sectionView)); !reflect.DeepEqual(got, want) {
		t.Errorf("marshalled back as %s\nwant JSON equal to %s", out, sectionView)
	}
}

func TestWalk(t *testing.T) {
	tree, err := ui.ReadView([]byte(`{"nodes":[{"type":"Section","props":{"title":[{"text":"T"}],"badge":{"type":"Badge","props":{"children":[{"text":"B"}]}},"children":[{"type":"List","props":{"items":[{"title":[{"text":"A"}]}]}}]}},{"type":"SumList","props":{"result":{"label":[{"text":"L"}],"value":{"type":"Text","props":{"children":[{"text":"V"}]}}},"rows":[{"label":[{"text":"R"}],"value":[{"text":"1"}]}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	if err := ui.Walk(tree, func(path string, ps ui.PropSpec, v any) error {
		paths = append(paths, path)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"nodes.0.props.badge",
		"nodes.0.props.badge.props.children",
		"nodes.0.props.children",
		"nodes.0.props.children.0.props.items",
		"nodes.0.props.children.0.props.items.0.title",
		"nodes.0.props.title",
		"nodes.1.props.result",
		"nodes.1.props.result.label",
		"nodes.1.props.result.value",
		"nodes.1.props.result.value.props.children",
		"nodes.1.props.rows",
		"nodes.1.props.rows.0.label",
		"nodes.1.props.rows.0.value",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("Walk visited\n%v\nwant\n%v", paths, want)
	}
}
