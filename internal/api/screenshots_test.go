package api

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// TestScreenshotDataFitsTheAPI keeps the README screenshots' sample answers in step with the API: make screenshots answers the web app with them.
func TestScreenshotDataFitsTheAPI(t *testing.T) {
	tests := []struct {
		file     string
		typeName string
		newValue func() any
	}{
		{"me.json", "Me", func() any { return new(Me) }},
		{"accounts.json", "List[Account]", func() any { return new(List[Account]) }},
		{"ui.json", "PluginUI", func() any { return new(PluginUI) }},
		{"home.json", "HomeScreen", func() any { return new(HomeScreen) }},
		{"wealth.json", "WealthScreen", func() any { return new(WealthScreen) }},
		{"holdings.json", "HoldingListScreen", func() any { return new(HoldingListScreen) }},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			file := "../../web/screenshots/data/" + tt.file
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			value := tt.newValue()
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			if err := dec.Decode(value); err != nil {
				t.Fatalf("%s no longer fits %s: %v; update the sample answers in web/screenshots/data", tt.file, tt.typeName, err)
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("encode %s as %s: %v", tt.file, tt.typeName, err)
			}
			var fromFile, fromType any
			if err := json.Unmarshal(data, &fromFile); err != nil {
				t.Fatalf("decode %s: %v", tt.file, err)
			}
			if err := json.Unmarshal(encoded, &fromType); err != nil {
				t.Fatalf("decode re-encoded %s: %v", tt.file, err)
			}
			if !reflect.DeepEqual(fromFile, fromType) {
				t.Fatalf("%s differs from %s encoded again (a field was added, renamed or changed its shape); update the sample answers in web/screenshots/data", tt.file, tt.typeName)
			}
		})
	}
}
