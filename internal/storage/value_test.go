package storage

import (
	"strings"
	"testing"
)

func TestAnIndexedValueIsTakenOnlyAsItsType(t *testing.T) {
	long := strings.Repeat("x", MaxIndexedText)
	for _, c := range []struct {
		typ, raw, want string // want "!" for refused
	}{
		{"string", `"2030/I"`, "2030/I"},
		{"string", `""`, ""},
		{"string", `"` + long + `"`, long},
		{"string", `"` + long + `x"`, "!"},
		{"string", `null`, "!"},
		{"string", `12`, "!"},
		{"string", `["a"]`, "!"},
		{"decimal", `"12.50"`, "12.50"},
		{"decimal", `12.50`, "12.50"},
		{"decimal", ` -0.000000000000000000000001 `, "-0.000000000000000000000001"},
		{"decimal", `"123456789012345678901234567890"`, "123456789012345678901234567890"},
		{"decimal", `1e5`, "!"},
		{"decimal", `"1e5"`, "!"},
		{"decimal", `"+1"`, "!"},
		{"decimal", `".5"`, "!"},
		{"decimal", `"5."`, "!"},
		{"decimal", `" 5"`, "!"},
		{"decimal", `"NaN"`, "!"},
		{"decimal", `null`, "!"},
		{"decimal", `true`, "!"},
		{"date", `"2026-11-20"`, "2026-11-20"},
		{"date", `"2024-02-29"`, "2024-02-29"},
		{"date", `"2026-02-29"`, "!"},
		{"date", `"0000-01-01"`, "!"},
		{"date", `"2026-1-20"`, "!"},
		{"date", `"2026-11-20T00:00:00Z"`, "!"},
		{"date", `20261120`, "!"},
		{"date", `null`, "!"},
	} {
		got, err := value(c.typ, []byte(c.raw))
		if c.want == "!" && err == nil {
			t.Errorf("%s %s = %q, want refused", c.typ, c.raw, got)
		} else if c.want != "!" && (err != nil || got != c.want) {
			t.Errorf("%s %s = %q, %v; want %q", c.typ, c.raw, got, err, c.want)
		}
	}
}
