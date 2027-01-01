package ui_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/strict"
	"github.com/grodt-app/grodt/sdk/ui"
)

func wantRefused(t *testing.T, err error, path, message string) {
	t.Helper()
	var de *strict.DecodeError
	if !errors.As(err, &de) || de.Path != path || !strings.Contains(de.Message, message) {
		t.Fatalf("got %v, want %s: ...%s...", err, path, message)
	}
}

// Each action result built with the SDK's types is written with its type and read back as it was.
func TestAnActionResultOfTheSDKsTypesReadsBackAsItWas(t *testing.T) {
	for _, r := range []sdk.ActionResult{
		sdk.CloseResult{},
		sdk.RefreshResult{},
		sdk.MessageResult{Text: "Not enough cash."},
		sdk.FieldErrorsResult{Fields: map[string]string{"face": "Must be at least 10,000."}},
		sdk.ViewResult{View: "catalog", Params: map[string]string{"q": "fix"}},
	} {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ui.ReadActionResult(b)
		if err != nil {
			t.Fatalf("%s: %v", b, err)
		}
		if !reflect.DeepEqual(got, r) {
			t.Errorf("%s read back as %#v", b, got)
		}
	}
	if b, _ := json.Marshal(sdk.CloseResult{}); string(b) != `{"type":"close"}` {
		t.Errorf("close is written as %s", b)
	}
}

func TestReadActionResultRefuses(t *testing.T) {
	for _, c := range []struct{ name, body, path, message string }{
		{"an unknown result", `{"type":"redirect"}`, "type", `must be one of "close", "fieldErrors", "message", "refresh", "view"`},
		{"no type", `{"text":"x"}`, "type", "is required"},
		{"a key of another result", `{"type":"close","text":"x"}`, "text", "is not a field"},
		{"an empty message", `{"type":"message","text":""}`, "text", "must not be empty"},
		{"a long message", `{"type":"message","text":"` + strings.Repeat("x", 2001) + `"}`, "text", "at most 2000 characters"},
		{"no field errors", `{"type":"fieldErrors","fields":{}}`, "fields", "at least one field"},
		{"a field error's bad name", `{"type":"fieldErrors","fields":{"face-amount":"x"}}`, "fields.face-amount", "must be a field name"},
		{"an empty field error", `{"type":"fieldErrors","fields":{"face":""}}`, "fields.face", "must not be empty"},
		{"a view's bad name", `{"type":"view","view":"Catalog"}`, "view", "must match"},
		{"a view's bad parameter", `{"type":"view","view":"catalog","params":{"a-b":"1"}}`, "params.a-b", "must be a key matching"},
		{"not an object", `[]`, "", "must be an object"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ui.ReadActionResult([]byte(c.body))
			wantRefused(t, err, c.path, c.message)
		})
	}
}

func TestCheckParamsCapsTheirNumber(t *testing.T) {
	params := map[string]string{}
	for i := range sdk.MaxParams + 1 {
		params[string(rune('a'+i))] = "x"
	}
	var de *strict.DecodeError
	if err := ui.CheckParams("params", params); !errors.As(err, &de) || de.Path != "params" {
		t.Errorf("21 parameters: %v", err)
	}
	if err := ui.CheckParams("params", map[string]string{"instrumentId": "x"}); err != nil {
		t.Errorf("one parameter: %v", err)
	}
}
