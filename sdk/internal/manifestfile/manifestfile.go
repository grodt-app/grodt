// Package manifestfile names a plugin's manifest in its folder and converts it to JSON: grodt-plugin.yaml, or
// manifest.json for a plugin built before it. It is the one place that rule and that conversion live, for the SDK and
// for sdk/manifest, which the SDK's own package cannot import.
package manifestfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	yamlv3 "go.yaml.in/yaml/v3"
	"sigs.k8s.io/yaml"
)

// File is the name of a plugin's manifest in its folder.
const File = "grodt-plugin.yaml"

// LegacyFile is the name of a plugin's manifest before File, which a plugin built before it still has.
const LegacyFile = "manifest.json"

// notFound is a folder with neither File nor LegacyFile: no plugin at all, which a scan leaves out as it leaves out a
// missing file.
type notFound struct{ dir string }

func (e notFound) Error() string { return fmt.Sprintf("no %s (or %s) in %s", File, LegacyFile, e.dir) }
func (e notFound) Unwrap() error { return fs.ErrNotExist }

// Find returns the path of the manifest in dir: File when it exists, else LegacyFile. It returns an error for a folder
// with neither, and any other error of reading the folder.
func Find(dir string) (string, error) {
	for _, name := range []string{File, LegacyFile} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return "", notFound{dir}
}

// ReadJSON returns the path of the manifest in dir and its bytes converted to JSON, which is the schema the Go types
// describe. A manifest that is not valid YAML is refused.
func ReadJSON(dir string) (path string, b []byte, err error) {
	if path, err = Find(dir); err != nil {
		return "", nil, err
	}
	if b, err = os.ReadFile(path); err != nil {
		return path, nil, err
	}
	if b, err = ToJSON(b); err != nil {
		return path, nil, err
	}
	return path, b, nil
}

// maxExpanded bounds a manifest's size once its YAML aliases are expanded, so a small manifest cannot expand to gigabytes.
const maxExpanded = 4 << 20

// ToJSON converts a manifest's bytes b, YAML, to JSON. YAML is a superset of JSON, so a JSON manifest converts to
// itself. A manifest that is not valid YAML is refused.
func ToJSON(b []byte) ([]byte, error) {
	var doc yamlv3.Node
	if err := yamlv3.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("the manifest is not valid YAML: %w", err)
	}
	if expandedSize(&doc, maxExpanded) > maxExpanded {
		return nil, errors.New("the manifest is larger than 4 MB once its YAML aliases are expanded")
	}
	js, err := yaml.YAMLToJSON(b)
	if err != nil {
		return nil, fmt.Errorf("the manifest is not valid YAML: %w", err)
	}
	return js, nil
}

// expandedSize returns the size of a YAML node tree, counting aliases where they point, stopping once it is over limit.
func expandedSize(root *yamlv3.Node, limit int) int {
	total := 0
	active := map[*yamlv3.Node]bool{}
	var walk func(n *yamlv3.Node)
	walk = func(n *yamlv3.Node) {
		if n == nil || total > limit {
			return
		}
		if n.Kind == yamlv3.AliasNode {
			if n.Alias == nil || active[n.Alias] {
				total++
				return
			}
			walk(n.Alias)
			return
		}
		active[n] = true
		defer delete(active, n)
		if n.Kind == yamlv3.ScalarNode {
			total += len(n.Value) + 1
			return
		}
		total++
		for _, child := range n.Content {
			if total > limit {
				return
			}
			walk(child)
		}
	}
	walk(root)
	return total
}
