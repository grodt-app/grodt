package manifest

import (
	"encoding/json"
	"reflect"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/internal/rules"
	"github.com/grodt-app/grodt/sdk/strict"
)

// Schema returns the JSON Schema (draft 2020-12) of sdk.Manifest, which an author's editor completes grodt-plugin.yaml
// with: every key and its type, which are required, and no other key.
func Schema() []byte {
	root := structSchema(reflect.TypeFor[sdk.Manifest]())
	root["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	root["title"] = "A Grodt plugin's manifest, grodt-plugin.yaml"
	properties := root["properties"].(map[string]any)
	properties["id"] = map[string]any{"type": "string", "pattern": rules.Name.String()}
	properties["apiVersion"] = map[string]any{"type": "integer", "const": sdk.APIVersion}
	b, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		panic(err) // the schema is maps of strings and numbers
	}
	return append(b, '\n')
}

// structSchema returns the schema of the struct t: its fields as properties, the ones that may be left out as not
// required, and no other key.
func structSchema(t reflect.Type) map[string]any {
	properties := map[string]any{}
	var required []string
	for i := range t.NumField() {
		f := t.Field(i)
		name := strict.JSONName(f)
		properties[name] = fieldSchema(f.Type)
		if !optional(f.Type) {
			required = append(required, name)
		}
	}
	s := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// optional says whether a manifest's value of type t may be left out: a pointer, a map, or a strict.Optional.
func optional(t reflect.Type) bool {
	return t.Kind() == reflect.Pointer || t.Kind() == reflect.Map || strict.IsOptional(t)
}

// fieldSchema returns the schema of a manifest's value of type t.
func fieldSchema(t reflect.Type) map[string]any {
	if strict.IsOptional(t) {
		t = t.Field(1).Type
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": fieldSchema(t.Elem())}
	case reflect.Struct:
		return structSchema(t)
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}
	}
	panic("manifest: no JSON Schema type for " + t.String())
}
