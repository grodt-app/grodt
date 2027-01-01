package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/grodt-app/grodt/sdk/manifest"
)

// The plugin template: the files of a new plugin's folder, as they are written. A file whose name ends in
// .tmpl is a text/template, given a templateData, and is written without that suffix; any other file is written as
// it is. The workflows are not templates, as GitHub's ${{ }} is not text/template's: they read the plugin's id from
// its manifest.
//
//go:embed all:template
var templateFiles embed.FS

// goVersion is the go line of the SDK's go.mod (a test checks it), which a new plugin's go.mod carries too.
const goVersion = "1.27.5"

// templateData is what the template's files are given.
type templateData struct {
	ID     string // the plugin's id
	Module string // its Go module's path
	Binary string // the name `go build` gives its binary, which .gitignore keeps out
	SDK    string // the SDK's version its go.mod requires
	Go     string // the Go version of its go.mod
}

var (
	// releasePattern is a version a module can be fetched at by its tag: vX.Y.Z, perhaps with a pre-release, without
	// build metadata such as +dirty.
	releasePattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)
	// pseudoPattern ends a pseudo-version, which Go gives a build from a commit that is not tagged.
	pseudoPattern = regexp.MustCompile(`[0-9]{14}-[0-9a-f]{12}$`)
	// modulePattern is what a module path given with -module may hold.
	modulePattern = regexp.MustCompile(`^[A-Za-z0-9.~_-]+(/[A-Za-z0-9.~_-]+)*$`)
)

// isRelease says whether v is a version a plugin can require the SDK at: a tag's, not a pseudo-version.
func isRelease(v string) bool { return releasePattern.MatchString(v) && !pseudoPattern.MatchString(v) }

// newPlugin runs `grodt-plugin new` with args, as the tool of version, and prints the next steps to stdout.
func newPlugin(args []string, version string, stdout io.Writer) error {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", "", "the folder to write, plugin-<id> by default")
	module := flags.String("module", "", "the module path, github.com/grodt-app/plugin-<id> by default")
	sdk := flags.String("sdk", "", "the SDK version to require, for a build of this tool without one")
	// The id may come before the flags or after them.
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%v", errUsage, err)
	}
	rest := flags.Args()
	if len(rest) == 0 {
		return errUsage
	}
	id := rest[0]
	if err := flags.Parse(rest[1:]); err != nil {
		return fmt.Errorf("%w\n%v", errUsage, err)
	}
	if flags.NArg() != 0 {
		return errUsage
	}

	if !manifest.ValidID(id) {
		return fmt.Errorf("the id %q %s, as a plugin's id does", id, manifest.IDRule)
	}
	if *dir == "" {
		*dir = "plugin-" + id
	}
	if *module == "" {
		*module = "github.com/grodt-app/plugin-" + id
	}
	if !modulePattern.MatchString(*module) {
		return fmt.Errorf("-module %q is not a module path, such as github.com/grodt-app/plugin-%s", *module, id)
	}
	switch {
	case *sdk != "" && !isRelease(*sdk):
		return fmt.Errorf("-sdk %q is not a version of the SDK, such as v1.4.0", *sdk)
	case *sdk == "" && isRelease(version):
		*sdk = version
	case *sdk == "":
		return errors.New("this grodt-plugin is a development build, with no SDK version of its own " +
			"to require: give the one the plugin should require with -sdk vX.Y.Z")
	}
	if err := checkEmpty(*dir); err != nil {
		return err
	}
	data := templateData{ID: id, Module: *module, Binary: path.Base(*module), SDK: *sdk, Go: goVersion}
	if err := writeTemplate(*dir, data); err != nil {
		return err
	}
	// The schema the manifest names, so that the author's editor completes it.
	if err := os.WriteFile(filepath.Join(*dir, "grodt-plugin.schema.json"), manifest.Schema(), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, `Wrote %[1]s: the Grodt plugin %[2]s, with one view on a navigation entry, requiring the SDK %[3]s.

Next:
  cd %[1]s
  go mod tidy    # fetches the SDK %[3]s; against an SDK not yet tagged, write a go.work (README, "Development")
  go vet ./... && go test ./... && go tool grodt-plugin build .
  git init && git add . && git commit -m "The plugin %[2]s, from grodt-plugin new"
`, *dir, id, *sdk)
	return nil
}

// checkEmpty returns an error unless dir is missing or an empty folder.
func checkEmpty(dir string) error {
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%s exists and is not a folder", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("%s exists and is not empty: give a new folder with -dir", dir)
	}
	return nil
}

// writeTemplate writes the template's files into dir, given data.
func writeTemplate(dir string, data templateData) error {
	root, err := fs.Sub(templateFiles, "template")
	if err != nil {
		return err
	}
	return fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(name, ".tmpl")))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		b, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, ".tmpl") {
			t, err := template.New(name).Option("missingkey=error").Parse(string(b))
			if err != nil {
				return err
			}
			var buf bytes.Buffer
			if err := t.Execute(&buf, data); err != nil {
				return err
			}
			b = buf.Bytes()
		}
		return os.WriteFile(out, b, 0o644)
	})
}
