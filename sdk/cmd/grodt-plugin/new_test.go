package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk/manifest"
)

// runNew runs `grodt-plugin new` with args, as a tool of the given version, and returns what it printed.
func runNew(t *testing.T, version string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(append([]string{"new"}, args...), version, &out)
	return out.String(), err
}

// sdkGo is the go line of the SDK's own go.mod, which a new plugin's go.mod carries too.
func sdkGo(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^go \S+$`).Find(b)
	if line == nil {
		t.Fatal("the SDK's go.mod has no go line")
	}
	return string(line)
}

// goIn runs the go command args in dir against the local SDK, through the go.work there, and fails the test unless
// it succeeds.
func goIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK="+filepath.Join(dir, "go.work"), "GOFLAGS=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// A new plugin is a working plugin folder: its manifest reads with the core's reader, and its checks, the CI's, pass
// against this SDK.
func TestNewWritesAPluginThatPassesItsChecks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plugin-hello")
	out, err := runNew(t, "(devel)", "hello", "-dir", dir, "-sdk", "v1.4.0")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"go.mod", "grodt-plugin.yaml", "main.go", "main_test.go", "README.md", ".gitignore",
		".github/workflows/ci.yml", ".github/workflows/release.yml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	for _, step := range []string{"go mod tidy", "git init"} {
		if !strings.Contains(out, step) {
			t.Errorf("the next steps do not name %q:\n%s", step, out)
		}
	}
	// The README links the plugin guide of the SDK it requires.
	if readme, _ := os.ReadFile(filepath.Join(dir, "README.md")); !strings.Contains(string(readme),
		"https://github.com/grodt-app/grodt/blob/sdk/v1.4.0/sdk/GUIDE.md") {
		t.Errorf("the README does not link the plugin guide at the SDK's tag:\n%s", readme)
	}

	b, err := os.ReadFile(filepath.Join(dir, "grodt-plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Read("hello", b)
	if err != nil {
		t.Fatalf("the core refuses the manifest: %v\n%s", err, b)
	}
	if m.Version != "0.1.0" || len(m.Navigation) != 1 {
		t.Errorf("version %q, navigation %+v", m.Version, m.Navigation)
	}

	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"module github.com/grodt-app/plugin-hello", sdkGo(t),
		"tool github.com/grodt-app/grodt/sdk/cmd/grodt-plugin", "require github.com/grodt-app/grodt/sdk v1.4.0"} {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(line) + `$`).Match(mod) {
			t.Errorf("go.mod has no line %q:\n%s", line, mod)
		}
	}
	if ignore, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); !strings.Contains(string(ignore), "go.work\n") ||
		!strings.Contains(string(ignore), "/bin/\n") {
		t.Errorf(".gitignore keeps neither go.work nor bin/ out:\n%s", ignore)
	}

	// The development of the README: an uncommitted go.work that points at the SDK's folder.
	sdkDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	work := strings.TrimPrefix(sdkGo(t), "go ")
	if err := os.WriteFile(filepath.Join(dir, "go.work"), []byte("go "+work+"\n\nuse .\n\nreplace github.com/grodt-app/grodt/sdk => "+sdkDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gofmt := exec.Command("gofmt", "-l", ".")
	gofmt.Dir = dir
	if out, err := gofmt.CombinedOutput(); err != nil || len(out) != 0 {
		t.Errorf("gofmt -l: %v\n%s", err, out)
	}
	goIn(t, dir, "vet", "./...")
	goIn(t, dir, "test", "./...")
	goIn(t, dir, "tool", "grodt-plugin", "build", ".")
	for _, p := range platforms {
		if _, err := os.Stat(filepath.Join(dir, "bin", p)); err != nil {
			t.Errorf("bin/%s: %v", p, err)
		}
	}
}

// The workflows are those of the plugin repositories, generic: the archive is named from the manifest's id, the tag
// must be the manifest's version.
func TestNewWritesGenericWorkflows(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x")
	if _, err := runNew(t, "v1.4.0", "hello", "-dir", dir); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	ci, release := read("ci.yml"), read("release.yml")
	for name, text := range map[string]string{"ci.yml": ci, "release.yml": release} {
		for _, want := range []string{"go vet ./...", "go test ./...", "go tool grodt-plugin build ."} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
		for _, want := range []string{"GOPRIVATE", "GRODT_SDK_TOKEN", "insteadOf"} {
			if strings.Contains(text, want) {
				t.Errorf("%s contains %q", name, want)
			}
		}
		if strings.Contains(text, "hello") {
			t.Errorf("%s names the plugin instead of reading its manifest", name)
		}
	}
	for _, want := range []string{`id="$(go tool grodt-plugin info id)"`, `want="v$(go tool grodt-plugin info version)"`,
		`"$id-$GITHUB_REF_NAME.tar.gz"`, `cp -r grodt-plugin.yaml bin "dist/$id/"`} {
		if !strings.Contains(release, want) {
			t.Errorf("release.yml lacks %q", want)
		}
	}
}

// grodt-plugin info prints the manifest's id or its version, the two a release's workflow asks of it, and refuses any
// other field.
func TestInfoPrintsTheManifestsIDAndVersion(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	if _, err := runNew(t, "v1.4.0", "hello", "-dir", dir); err != nil {
		t.Fatal(err)
	}
	info := func(args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		err := run(append([]string{"info"}, args...), "v1.4.0", &out)
		return out.String(), err
	}
	for _, c := range []struct{ field, want string }{{"id", "hello\n"}, {"version", "0.1.0\n"}} {
		if got, err := info(c.field, "-dir", dir); err != nil || got != c.want {
			t.Errorf("info %s = %q, %v; want %q", c.field, got, err, c.want)
		}
		if got, err := info("-dir", dir, c.field); err != nil || got != c.want {
			t.Errorf("info -dir %s %s = %q, %v; want %q", dir, c.field, got, err, c.want)
		}
	}
	if _, err := info("name", "-dir", dir); err == nil || !strings.Contains(err.Error(), "give id or version") {
		t.Errorf("info name = %v, want a refusal", err)
	}
}

// The SDK a new plugin requires is the tool's own version, or for a development build, which has none, the version
// given with -sdk.
func TestNewRequiresTheToolsOwnSDK(t *testing.T) {
	requires := func(t *testing.T, version string, args ...string) (string, error) {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "p")
		if _, err := runNew(t, version, append([]string{"hello", "-dir", dir}, args...)...); err != nil {
			return "", err
		}
		mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		return regexp.MustCompile(`(?m)^require github.com/grodt-app/grodt/sdk (\S+)$`).FindStringSubmatch(string(mod))[1], nil
	}
	for _, c := range []struct{ tool, sdk, want string }{
		{"v1.4.0", "", "v1.4.0"},
		{"v1.4.0-rc.1", "", "v1.4.0-rc.1"},
		{"(devel)", "v1.4.0", "v1.4.0"},
		{"", "v1.5.2", "v1.5.2"},
	} {
		var args []string
		if c.sdk != "" {
			args = []string{"-sdk", c.sdk}
		}
		if got, err := requires(t, c.tool, args...); err != nil || got != c.want {
			t.Errorf("tool %q, -sdk %q: requires %q, %v; want %q", c.tool, c.sdk, got, err, c.want)
		}
	}
	// A development build, from a checkout, has no version of its own to give.
	for _, tool := range []string{"(devel)", "", "v1.4.1-0.20261125054700-0123456789ab", "v1.4.0+dirty"} {
		if _, err := requires(t, tool); err == nil || !strings.Contains(err.Error(), "-sdk vX.Y.Z") {
			t.Errorf("tool %q without -sdk: %v, want it to ask for -sdk vX.Y.Z", tool, err)
		}
	}
	for _, sdk := range []string{"1.4.0", "v1.4", "latest", "v1.4.0 "} {
		if _, err := requires(t, "(devel)", "-sdk", sdk); err == nil || !strings.Contains(err.Error(), "-sdk") {
			t.Errorf("-sdk %q: %v, want a refusal", sdk, err)
		}
	}
}

// -module sets the module's path, and with it the binary .gitignore keeps out.
func TestNewTakesTheModulePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	if _, err := runNew(t, "v1.4.0", "hello", "-dir", dir, "-module", "example.com/someone/grodt-hello"); err != nil {
		t.Fatal(err)
	}
	mod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	ignore, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if !strings.HasPrefix(string(mod), "module example.com/someone/grodt-hello\n") ||
		!strings.Contains(string(ignore), "/grodt-hello\n") {
		t.Errorf("go.mod:\n%s\n.gitignore:\n%s", mod, ignore)
	}
	if _, err := runNew(t, "v1.4.0", "hello", "-dir", filepath.Join(t.TempDir(), "q"), "-module", `a "b"`); err == nil {
		t.Error("a module path with a space and quotes is taken")
	}
}

// The folder defaults to plugin-<id> in the current folder; a folder that exists but is empty is taken.
func TestNewWritesIntoPluginIDByDefault(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := runNew(t, "v1.4.0", "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("plugin-hello", "grodt-plugin.yaml")); err != nil {
		t.Error(err)
	}
	if err := os.Mkdir("empty", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runNew(t, "v1.4.0", "-dir", "empty", "hello"); err != nil {
		t.Errorf("an empty folder, with the flag before the id: %v", err)
	}
}

func TestNewRefuses(t *testing.T) {
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "notes.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a capital in the id", []string{"Hello", "-dir", filepath.Join(t.TempDir(), "p")}, `the id "Hello" must match ^[a-z][a-z0-9-]{0,47}$`},
		{"an id starting with a digit", []string{"1x", "-dir", filepath.Join(t.TempDir(), "p")}, `the id "1x" must match`},
		{"an id with an underscore", []string{"my_plugin", "-dir", filepath.Join(t.TempDir(), "p")}, `the id "my_plugin" must match`},
		{"an id too long", []string{strings.Repeat("a", 49), "-dir", filepath.Join(t.TempDir(), "p")}, "must match"},
		{"no id", []string{"-dir", filepath.Join(t.TempDir(), "p")}, "grodt-plugin new <id> [-dir <dir>]"},
		{"two ids", []string{"a", "b"}, "grodt-plugin new <id> [-dir <dir>]"},
		{"a folder with files", []string{"hello", "-dir", full}, full + " exists and is not empty"},
		{"a file", []string{"hello", "-dir", file}, file + " exists and is not a folder"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := runNew(t, "v1.4.0", c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v, want %q", err, c.want)
			}
		})
	}
	if entries, _ := os.ReadDir(full); len(entries) != 1 {
		t.Errorf("the folder with files now holds %d entries", len(entries))
	}
}
