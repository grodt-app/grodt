package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// A plugin's manifest may be grodt-plugin.yaml: YAML, which may hold comments. A folder that holds it and a
// manifest.json both is read from the YAML one.
func TestAPluginWithGrodtPluginYamlIsFoundAndRuns(t *testing.T) {
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	if err := os.Remove(filepath.Join(folder, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	yaml := `# The probe's manifest, YAML, as a plugin's manifest may be: a comment like this one is fine.
id: probe
name: Probe
version: "1.0.0"
description: The test plugin of the acceptance tests.
# The plugin API this manifest is for.
apiVersion: 2
`
	manifest := filepath.Join(folder, "grodt-plugin.yaml")
	if err := os.WriteFile(manifest, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	_, c := start(t)
	if p := enable(t, c, "probe"); p.Status != "running" {
		t.Fatalf("enabling the plugin whose manifest is grodt-plugin.yaml answered %+v (error %v), want running", p, p.Error)
	}
	if w := callWhoami(t, c, "probe", nil); w.PID == 0 {
		t.Error("the plugin's route answered without a pid")
	}

	// Both files now: the YAML one, at another version, is the manifest the core reads.
	next := strings.Replace(yaml, `"1.0.0"`, `"2.0.0"`, 1)
	replaceFile(t, manifest, []byte(next))
	legacy := `{"id":"probe","name":"Probe","version":"1.0.0","description":"The test plugin of the acceptance tests.","apiVersion":2}`
	if err := os.WriteFile(filepath.Join(folder, "manifest.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool {
		return p.Version != nil && *p.Version == "2.0.0"
	})
}
