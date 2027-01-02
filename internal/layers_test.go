package internal_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/grodt-app/grodt"

// layers is the layer of each internal package. A package may import ours
// only from a lower layer, never one of its own. Keep this table and
// docs/layout.md in step: a new package gets a layer in both, and in
// the same change.
var layers = map[string]int{
	"internal/db":           0,
	"internal/api":          0,
	"internal/designtokens": 0,
	"internal/updater":      0,
	"internal/splits":       1,
	"internal/auth":         2,
	"internal/format":       2,
	"internal/storage":      2,
	"internal/ledger":       2,
	"internal/places":       2,
	"internal/imports":      2,
	"internal/jobs":         2,
	"internal/limits":       2,
	"internal/plugins":      2,
	"internal/dbtest":       2,
	"internal/fx":           3,
	"internal/installs":     3,
	"internal/backup":       3,
	"internal/batch":        3,
	"internal/prices":       3,
	"internal/demo":         4,
	"internal/figures":      4,
	"internal/screens":      5,
	"internal/server":       6,
	"internal/apitest":      7,
}

// TestPackagesImportDownwards checks that the core's packages import ours
// downwards only, by the layers in the table above, and reports every
// violation at once.
func TestPackagesImportDownwards(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot find this test file")
	}
	root := filepath.Dir(filepath.Dir(file))

	var problems []string
	seen := map[string]bool{}

	for _, dir := range []string{"internal", "cmd", "sdk"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			pkg := path.Dir(rel)
			testFile := strings.HasSuffix(rel, "_test.go")
			if strings.HasPrefix(pkg, "internal/") && !isQ(pkg) {
				seen[pkg] = true
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
				return nil
			}
			for _, spec := range f.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					problems = append(problems, fmt.Sprintf("%s: bad import %s", rel, spec.Path.Value))
					continue
				}
				if !strings.HasPrefix(imp, modulePath+"/") {
					continue
				}
				target := strings.TrimPrefix(imp, modulePath+"/")
				if msg := checkImport(rel, pkg, target, testFile); msg != "" {
					problems = append(problems, msg)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}

	for pkg := range seen {
		if _, ok := layers[pkg]; !ok {
			problems = append(problems, noLayer(pkg))
		}
	}

	sort.Strings(problems)
	if len(problems) > 0 {
		t.Fatalf("packages import upwards:\n%s", strings.Join(problems, "\n"))
	}
}

// checkImport returns what rule a file's import breaks, or "".
func checkImport(file, pkg, target string, testFile bool) string {
	if pkg == "sdk" || strings.HasPrefix(pkg, "sdk/") {
		if target == "internal" || strings.HasPrefix(target, "internal/") {
			return fmt.Sprintf("%s imports %s: no file under sdk/ imports the core", file, target)
		}
		return ""
	}
	if pkg == "cmd" || strings.HasPrefix(pkg, "cmd/") {
		return ""
	}
	if pkg != "internal" && !strings.HasPrefix(pkg, "internal/") {
		return ""
	}
	if target == "cmd" || strings.HasPrefix(target, "cmd/") {
		return fmt.Sprintf("%s imports %s: nothing under internal/ imports cmd/", file, target)
	}
	if target != "internal" && !strings.HasPrefix(target, "internal/") {
		return ""
	}
	if isQ(pkg) {
		if target != "internal/db" {
			return fmt.Sprintf("%s imports %s: a q package imports only internal/db", file, target)
		}
		return ""
	}
	if pkg == "internal" {
		return ""
	}
	if target == pkg {
		// An external test package (foo_test) imports its own package (foo).
		return ""
	}
	if isQ(target) {
		parent := path.Dir(target)
		if pkg != parent {
			return fmt.Sprintf("%s imports %s: only %s and its tests may import it", file, target, parent)
		}
		return ""
	}
	if testFile && (target == "internal/dbtest" || target == "internal/apitest") {
		return ""
	}
	from, ok := layers[pkg]
	if !ok {
		return "" // the package table below reports it
	}
	to, ok := layers[target]
	if !ok {
		return noLayer(target) + fmt.Sprintf(" (%s imports it)", file)
	}
	if to >= from {
		return fmt.Sprintf("%s imports %s: %s is layer %d, at or above %s's layer %d; a package may import only a lower layer",
			file, target, target, to, pkg, from)
	}
	return ""
}

// isQ reports whether pkg is an sqlc output package, internal/<parent>/q.
func isQ(pkg string) bool {
	return strings.HasPrefix(pkg, "internal/") && strings.HasSuffix(pkg, "/q") && strings.Count(pkg, "/") == 2
}

func noLayer(pkg string) string {
	return fmt.Sprintf("%s has no layer: add it to the table in this test and to docs/layout.md", pkg)
}
