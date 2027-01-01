package strict_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk/strict"
)

type money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

type order struct {
	Name     string          `json:"name"`
	Price    money           `json:"price"`
	Quantity decimal.Decimal `json:"quantity"`
	Count    int             `json:"count"`
	Done     bool            `json:"done"`
	Note     *string         `json:"note"`
	Tags     []string        `json:"tags"`
	Limits   map[string]int  `json:"limits"`
}

const valid = `{"name":"a","price":{"amount":"12.50","currency":"EUR"},"quantity":"0.12345678","count":3,"done":true,"note":null,"tags":["x"],"limits":{"a":1}}`

func TestDecodeAcceptsAValidRequest(t *testing.T) {
	var o order
	if err := strict.Decode(strings.NewReader(valid), &o); err != nil {
		t.Fatal(err)
	}
	if o.Name != "a" || o.Price.Amount.String() != "12.5" || o.Price.Currency != "EUR" ||
		!o.Quantity.Equal(decimal.RequireFromString("0.12345678")) || o.Count != 3 || !o.Done || o.Note != nil ||
		len(o.Tags) != 1 || o.Tags[0] != "x" || len(o.Limits) != 1 || o.Limits["a"] != 1 {
		t.Fatalf("decoded %+v", o)
	}
}

// wantRefused says err is a *strict.DecodeError at path whose message holds message.
func wantRefused(t *testing.T, err error, path, message string) {
	t.Helper()
	var de *strict.DecodeError
	if !errors.As(err, &de) || de.Path != path || !strings.Contains(de.Message, message) {
		t.Fatalf("got %v, want %s: ...%s...", err, path, message)
	}
}

func TestDecodeRefuses(t *testing.T) {
	for _, c := range []struct{ name, body, path, message string }{
		{"an unknown field", strings.Replace(valid, `"count":3`, `"count":3,"extra":1`, 1), "extra", "is not a field"},
		{"a wrongly cased key", strings.Replace(valid, `"name"`, `"Name"`, 1), "Name", `did you mean "name"?`},
		{"a number for money", strings.Replace(valid, `"12.50"`, `12.50`, 1), "price.amount", "must be a decimal string"},
		{"a number for a quantity", strings.Replace(valid, `"0.12345678"`, `0.12345678`, 1), "quantity", "must be a decimal string"},
		{"more than 8 decimals", strings.Replace(valid, `"0.12345678"`, `"0.123456789"`, 1), "quantity", "at most 8 decimals"},
		{"21 digits before the point", strings.Replace(valid, `"0.12345678"`, `"123456789012345678901"`, 1), "quantity", "must have at most 20 digits before the decimal point"},
		{"21 digits before the point with leading zeros", strings.Replace(valid, `"0.12345678"`, `"000000000000000000001"`, 1), "quantity", "must have at most 20 digits before the decimal point"},
		{"an exponent", strings.Replace(valid, `"0.12345678"`, `"1e3"`, 1), "quantity", "must be a decimal string"},
		{"a fraction for a count", strings.Replace(valid, `"count":3`, `"count":3.5`, 1), "count", "whole number"},
		{"null for a required value", strings.Replace(valid, `"name":"a"`, `"name":null`, 1), "name", "must not be null"},
		{"a missing required key", strings.Replace(valid, `"count":3,`, ``, 1), "count", "is required"},
		{"a repeated key", strings.Replace(valid, `"count":3`, `"count":3,"count":4`, 1), "count", "given twice"},
		{"a wrong type in a list", strings.Replace(valid, `["x"]`, `["x",1]`, 1), "tags.1", "must be a string"},
		{"a wrong type in a map", strings.Replace(valid, `{"a":1}`, `{"a":1,"b":"2"}`, 1), "limits.b", "whole number"},
		{"a repeated map key", strings.Replace(valid, `{"a":1}`, `{"a":1,"a":2}`, 1), "limits.a", "given twice"},
		{"a list for a map", strings.Replace(valid, `{"a":1}`, `[1]`, 1), "limits", "must be an object"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantRefused(t, strict.Decode(strings.NewReader(c.body), &order{}), c.path, c.message)
		})
	}
}

func TestDecodeTakesTwentyDigitsBeforeThePoint(t *testing.T) {
	for _, s := range []string{"12345678901234567890", "-12345678901234567890.5"} {
		var o order
		body := strings.Replace(valid, `"0.12345678"`, `"`+s+`"`, 1)
		if err := strict.Decode(strings.NewReader(body), &o); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestDecodeAcceptsAMissingNullableKeyAsNil(t *testing.T) {
	note := "set"
	o := order{Note: &note, Limits: map[string]int{"old": 1}}
	body := strings.Replace(strings.Replace(valid, `"note":null,`, ``, 1), `,"limits":{"a":1}`, ``, 1)
	if err := strict.Decode(strings.NewReader(body), &o); err != nil {
		t.Fatal(err)
	}
	if o.Note != nil || o.Limits != nil {
		t.Fatalf("note = %v, limits = %v, want nil", o.Note, o.Limits)
	}
}

func TestDecodeRefusesWhatIsNotOneObject(t *testing.T) {
	for _, body := range []string{``, `{`, `[]`, valid + `{}`, `{"name":"a"`} {
		if err := strict.Decode(strings.NewReader(body), &order{}); err == nil {
			t.Errorf("%q: decoded without an error", body)
		}
	}
}

func TestDecodeTellsALeftOutOptionalFromNullAndAValue(t *testing.T) {
	type update struct {
		Icon strict.Optional[string] `json:"icon"`
	}
	for _, c := range []struct {
		body  string
		set   bool
		value string // "" for nil
	}{
		{`{}`, false, ""},
		{`{"icon":null}`, true, ""},
		{`{"icon":"MdStar"}`, true, "MdStar"},
	} {
		u := update{Icon: strict.Optional[string]{Set: true, Value: new("old")}}
		if err := strict.Decode(strings.NewReader(c.body), &u); err != nil {
			t.Fatalf("%s: %v", c.body, err)
		}
		if u.Icon.Set != c.set || (u.Icon.Value == nil) != (c.value == "") || (u.Icon.Value != nil && *u.Icon.Value != c.value) {
			t.Errorf("%s decoded as %+v, want set %v and value %q", c.body, u.Icon, c.set, c.value)
		}
	}
	var de *strict.DecodeError
	if err := strict.Decode(strings.NewReader(`{"icon":1}`), &update{}); !errors.As(err, &de) || de.Path != "icon" {
		t.Errorf(`{"icon":1}: got %v, want an error on icon`, err)
	}
}

// A union: an interface whose values are one of several structs, told apart by the key "type".
type shape interface{ area() int }

type square struct {
	Side int `json:"side"`
}

type rect struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Label  *string `json:"label"`
}

func (s square) area() int { return s.Side * s.Side }
func (r rect) area() int   { return r.Width * r.Height }

type drawing struct {
	Shapes []shape `json:"shapes"`
	Main   shape   `json:"main"`
}

func init() { strict.Union(map[string]shape{"square": square{}, "rect": rect{}}) }

func TestDecodeReadsAUnionByItsTypeKeyWhereverItIs(t *testing.T) {
	var d drawing
	body := `{"shapes":[{"type":"square","side":2},{"width":2,"type":"rect","height":3}],"main":{"side":5,"type":"square"}}`
	if err := strict.Decode(strings.NewReader(body), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Shapes) != 2 || d.Shapes[0] != (square{2}) || d.Shapes[1].(rect).Width != 2 || d.Shapes[1].area() != 6 ||
		d.Main != (square{5}) {
		t.Fatalf("decoded %+v", d)
	}
	if v := strict.Variants(reflect.TypeFor[shape]()); len(v) != 2 || v["rect"] != reflect.TypeFor[rect]() {
		t.Errorf("Variants(shape) = %v", v)
	}
	if v := strict.Variants(reflect.TypeFor[money]()); v != nil {
		t.Errorf("Variants(money) = %v, want nil", v)
	}
}

func TestDecodeRefusesABadUnion(t *testing.T) {
	const main = `"main":{"type":"square","side":1}`
	for _, c := range []struct{ name, body, path, message string }{
		{"no type", `{"shapes":[{"side":2}],` + main + `}`, "shapes.0.type", "is required"},
		{"an unknown type", `{"shapes":[{"type":"circle","r":2}],` + main + `}`, "shapes.0.type", `must be one of "rect", "square"`},
		{"a type that is not a string", `{"shapes":[{"type":1,"side":2}],` + main + `}`, "shapes.0.type", "must be a string"},
		{"a repeated type", `{"shapes":[{"type":"square","type":"rect","side":2}],` + main + `}`, "shapes.0.type", "given twice"},
		{"a key of another variant", `{"shapes":[{"type":"square","side":2,"width":3}],` + main + `}`, "shapes.0.width", "is not a field"},
		{"a wrongly cased key", `{"shapes":[{"type":"square","Side":2}],` + main + `}`, "shapes.0.Side", `did you mean "side"?`},
		{"a missing key", `{"shapes":[{"type":"rect","width":2}],` + main + `}`, "shapes.0.height", "is required"},
		{"a wrong value", `{"shapes":[{"type":"rect","width":2,"height":"3"}],` + main + `}`, "shapes.0.height", "whole number"},
		{"null", `{"shapes":[null],` + main + `}`, "shapes.0", "must not be null"},
		{"a list", `{"shapes":[[]],` + main + `}`, "shapes.0", "must be an object"},
		{"a missing union", `{"shapes":[]}`, "main", "is required"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantRefused(t, strict.Decode(strings.NewReader(c.body), &drawing{}), c.path, c.message)
		})
	}
}

// A body that is itself a union, such as a plugin's action result, is read as one of its variants.
func TestDecodeReadsABodyThatIsAUnion(t *testing.T) {
	var s shape
	if err := strict.Decode(strings.NewReader(`{"side":3,"type":"square"}`), &s); err != nil || s != (square{3}) {
		t.Fatalf("decoded %+v, %v", s, err)
	}
	for body, path := range map[string]string{`{"type":"circle"}`: "type", `{"type":"square","side":1,"r":2}`: "r"} {
		var de *strict.DecodeError
		if err := strict.Decode(strings.NewReader(body), &s); !errors.As(err, &de) || de.Path != path {
			t.Errorf("%s: got %v, want an error at %s", body, err, path)
		}
	}
	if err := strict.Decode(strings.NewReader(`{"type":"square","side":1} {}`), &s); err == nil {
		t.Error("a union with something after it was read")
	}
}
