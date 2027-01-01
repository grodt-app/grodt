package manifest_test

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/strict"
)

// update rewrites testdata/keys.txt with the keys as they are now.
var update = flag.Bool("update", false, "rewrite testdata/keys.txt")

// The manifest's keys keep their names: the plugin contract is frozen as additive only, so from then on a
// key may be added, and a change of a line is a break.
func TestManifestKeysKeepTheirNames(t *testing.T) {
	got := manifestKeys()
	path := filepath.Join("testdata", "keys.txt")
	if *update {
		if err := os.WriteFile(path, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Fields(string(b)); !slices.Equal(got, want) {
		t.Errorf("the manifest's keys are %v, and %s holds %v.\nThe plugin contract is frozen: after it only added keys are allowed. Run this test with -update to write the list.", got, path, want)
	}
}

// manifestKeys returns every key path of sdk.Manifest, sorted: each key, a map's entry as *, and the keys of the
// structs under them, such as jobs.*.scope.
func manifestKeys() []string {
	var keys []string
	var walk func(prefix string, t reflect.Type)
	walk = func(prefix string, t reflect.Type) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() == reflect.Map {
			walk(prefix+".*", t.Elem())
			return
		}
		if t.Kind() != reflect.Struct {
			return
		}
		for i := range t.NumField() {
			f := t.Field(i)
			key := strict.JSONName(f)
			if prefix != "" {
				key = prefix + "." + key
			}
			keys = append(keys, key)
			walk(key, f.Type)
		}
	}
	walk("", reflect.TypeFor[sdk.Manifest]())
	slices.Sort(keys)
	return keys
}
