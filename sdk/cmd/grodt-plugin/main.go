// Command grodt-plugin is the plugin build tool, in the SDK's module, so that a plugin repository
// pins it with the SDK by one requirement and runs it as `go tool grodt-plugin build .`.
//
// `grodt-plugin build <dir>` checks the manifest in dir, grodt-plugin.yaml or manifest.json for a plugin built before
// it, as the core reads it, then cross-compiles the main package in dir into dir/bin/<goos>-<goarch> for each platform
// a plugin ships for: static, without C, trimmed and stripped.
//
// `grodt-plugin info <field> [-dir <dir>]` prints the manifest's id or version, for a release's workflow.
//
// `grodt-plugin schema` prints the manifest's JSON Schema, for an author's editor (schema.go in sdk/manifest).
//
// `grodt-plugin new <id> [-dir <dir>] [-module <path>] [-sdk vX.Y.Z]` writes a new plugin's folder, the plugin
// template (new.go).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/grodt-app/grodt/sdk/internal/buildinfo"
	"github.com/grodt-app/grodt/sdk/manifest"
)

// platforms are the binaries a plugin folder holds: the Pi, a PC server and a Mac for development.
var platforms = []string{"linux-arm64", "linux-amd64", "darwin-arm64"}

const usage = "usage: grodt-plugin build <dir>\n       grodt-plugin info <field> [-dir <dir>]\n" +
	"       grodt-plugin schema\n       grodt-plugin new <id> [-dir <dir>] [-module <path>] [-sdk vX.Y.Z]"

// errUsage is a command line the tool does not take; it exits with 2.
var errUsage = errors.New(usage)

func main() {
	if err := run(os.Args[1:], toolVersion(), os.Stdout); errors.Is(err, errUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	} else if err != nil {
		fmt.Fprintln(os.Stderr, "grodt-plugin:", err)
		os.Exit(1)
	}
}

// run runs the command args as the tool of version, the SDK module's version it was built at ("" or "(devel)" when
// it has none), printing to stdout.
func run(args []string, version string, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "build":
		if len(args) != 2 {
			return errUsage
		}
		return build(args[1], stdout)
	case "info":
		return info(args[1:], stdout)
	case "schema":
		if len(args) != 1 {
			return errUsage
		}
		_, err := stdout.Write(manifest.Schema())
		return err
	case "new":
		return newPlugin(args[1:], version, stdout)
	}
	return errUsage
}

// toolVersion is the version of the SDK module this tool was built from.
func toolVersion() string { return buildinfo.SDKVersion() }

func build(dir string, stdout io.Writer) error {
	path, err := manifest.Find(dir)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w", path, err)
	}
	// A plugin's source folder, such as a repository's checkout, need not be named as the plugin; the folder it is
	// installed in must be, which the core checks. Any other fault in the id is still found by manifest.Read, whose
	// message a refused manifest gets.
	var named struct {
		ID string `json:"id"`
	}
	yaml.Unmarshal(b, &named)
	if _, err := manifest.Read(named.ID, b); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for _, p := range platforms {
		goos, goarch, _ := strings.Cut(p, "-")
		out := filepath.Join("bin", p)
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", out, ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
		if output, err := cmd.CombinedOutput(); err != nil {
			msg := fmt.Sprintf("building %s: %v\n%s", out, err, output)
			// A go.mod that only requires the SDK fails with go's own advice, which is not the whole fix.
			tidy := exec.Command("go", "mod", "tidy", "-diff")
			tidy.Dir = dir
			if tidy.Run() != nil {
				msg += "go.mod and go.sum are not tidy: run `go mod tidy` in " + dir + ", then build again"
			}
			return errors.New(strings.TrimSpace(msg))
		}
		info, err := os.Stat(filepath.Join(dir, out))
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s: %.1f MB\n", filepath.Join(dir, out), float64(info.Size())/1e6)
	}
	return nil
}

// info runs `grodt-plugin info` with args, printing the field of the manifest in the folder -dir, "." by default: its
// id or its version, the two a release's workflow asks of it.
func info(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("info", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "the plugin's folder")
	// The field may come before the flags or after them, as the id of new.
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%v", errUsage, err)
	}
	rest := flags.Args()
	if len(rest) == 0 {
		return errUsage
	}
	field := rest[0]
	if err := flags.Parse(rest[1:]); err != nil {
		return fmt.Errorf("%w\n%v", errUsage, err)
	}
	if flags.NArg() != 0 {
		return errUsage
	}
	if field != "id" && field != "version" {
		return fmt.Errorf("%q is not a field this prints: give id or version", field)
	}
	path, err := manifest.Find(*dir)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w", path, err)
	}
	var m struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if field == "version" {
		fmt.Fprintln(stdout, m.Version)
	} else {
		fmt.Fprintln(stdout, m.ID)
	}
	return nil
}
