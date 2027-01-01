package manifest_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/grodt-app/grodt/sdk/manifest"
)

// Every manifest of the guide is one the schema completes: it has only keys the schema allows, and the required ones.
func TestSchemaAcceptsTheGuidesManifests(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal(manifest.Schema(), &schema); err != nil {
		t.Fatalf("the schema is not JSON: %v", err)
	}
	n := 0
	for _, text := range guideManifests(t) {
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("a manifest of the guide does not read: %v\n%s", err, text)
		}
		checkSchema(t, "", doc, schema)
		n++
	}
	if n < 3 {
		t.Errorf("the guide has %d manifests, want the three of its examples", n)
	}
}

// guideManifests returns the manifests of the guide: its YAML blocks that declare an apiVersion, as the SDK's own test
// finds them.
func guideManifests(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	var manifests []string
	for _, m := range regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(string(b), -1) {
		if strings.Contains(m[1], "apiVersion:") {
			manifests = append(manifests, m[1])
		}
	}
	return manifests
}

// checkSchema walks the value against the schema: every key of an object is one the schema allows, and each key the
// schema requires is there. It checks no more than keys, so it needs no JSON Schema library.
func checkSchema(t *testing.T, path string, value any, schema map[string]any) {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		return // a string, a number, a boolean or a list: the schema says nothing more to check here
	}
	properties, _ := schema["properties"].(map[string]any)
	additional, hasAdditional := schema["additionalProperties"].(map[string]any)
	for key, child := range object {
		where := key
		if path != "" {
			where = path + "." + key
		}
		if property, ok := properties[key]; ok {
			checkSchema(t, where, child, property.(map[string]any))
		} else if hasAdditional {
			checkSchema(t, where, child, additional)
		} else {
			t.Errorf("%s: the schema has no such key", where)
		}
	}
	if required, ok := schema["required"].([]any); ok {
		for _, key := range required {
			if _, ok := object[key.(string)]; !ok {
				t.Errorf("%s: the schema requires the key %q", path, key)
			}
		}
	}
}
