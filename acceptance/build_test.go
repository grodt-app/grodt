package acceptance

import (
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The build tool builds a plugin outside this repository, which reaches the SDK by its module path, for every
// platform: static, without C, trimmed and stripped. The binary for this platform runs under Grodt.
func TestTheBuildToolBuildsAPluginOutsideTheRepositoryForEveryPlatform(t *testing.T) {
	t.Parallel()
	bin := filepath.Dir(probeBinary(t)) // built from a copy of testdata/probe in a temporary folder
	for _, p := range []struct {
		name, goos, goarch string
		machine            elf.Machine
	}{
		{"linux-arm64", "linux", "arm64", elf.EM_AARCH64},
		{"linux-amd64", "linux", "amd64", elf.EM_X86_64},
		{"darwin-arm64", "darwin", "arm64", 0},
	} {
		file := filepath.Join(bin, p.name)
		info, err := buildinfo.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		settings := map[string]string{}
		for _, s := range info.Settings {
			settings[s.Key] = s.Value
		}
		// -ldflags is not recorded with -trimpath; stripping is seen in the file below.
		for key, want := range map[string]string{"CGO_ENABLED": "0", "-trimpath": "true", "GOOS": p.goos, "GOARCH": p.goarch} {
			if settings[key] != want {
				t.Errorf("%s was built with %s=%q, want %q", p.name, key, settings[key], want)
			}
		}
		sdk := false
		for _, d := range info.Deps {
			sdk = sdk || d.Path == "github.com/grodt-app/grodt/sdk" && d.Replace != nil
		}
		if !sdk {
			t.Errorf("%s does not use the SDK by its module path, replaced by this checkout's", p.name)
		}
		if p.goos == "darwin" {
			f, err := macho.Open(file)
			if err != nil || f.Cpu != macho.CpuArm64 || f.Type != macho.TypeExec {
				t.Fatalf("%s is not a Mach-O arm64 executable: %v", p.name, err)
			}
			if f.Segment("__DWARF") != nil {
				t.Errorf("%s is not stripped", p.name)
			}
			continue
		}
		f, err := elf.Open(file)
		if err != nil || f.Machine != p.machine {
			t.Fatalf("%s is not an ELF %s executable: %v", p.name, p.machine, err)
		}
		for _, prog := range f.Progs {
			if prog.Type == elf.PT_INTERP || prog.Type == elf.PT_DYNAMIC {
				t.Errorf("%s is linked dynamically", p.name)
			}
		}
		for _, s := range f.Sections {
			if s.Name == ".symtab" || strings.HasPrefix(s.Name, ".debug") || strings.HasPrefix(s.Name, ".zdebug") {
				t.Errorf("%s is not stripped: it has %s", p.name, s.Name)
			}
		}
	}

	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, c := start(t)
	if p := enable(t, c, "probe"); p.Status != "running" {
		t.Fatalf("enabling the built probe answered %+v (error %v), want running", p, p.Error)
	}
	w := callWhoami(t, c, "probe", nil)
	srv.stop()
	waitUntilGone(t, w.PID, "the server stopped")
}

// The build tool checks the manifest with the core's reader before it builds, and refuses it with the core's message
// (see TestThePluginFolderIsReadAndEveryManifestErrorIsListed), building nothing.
func TestTheBuildToolRefusesABrokenManifestWithTheCoresMessage(t *testing.T) {
	t.Parallel()
	for folder, message := range map[string]string{
		"unknown-key": "hooks: is not a field",
		"wrong-api":   "apiVersion: must be 2, the plugin API this Grodt supports, not 3",
	} {
		dir := filepath.Join(t.TempDir(), folder)
		if err := copyProbe(dir); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join("testdata", "plugins", folder, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := buildPlugin(dir)
		if want := filepath.Join(dir, "manifest.json") + ": " + message; err == nil || !strings.Contains(out, want) {
			t.Errorf("building %s = %v:\n%s\nwant a failure with %q", folder, err, out, want)
		}
		if _, err := os.Stat(filepath.Join(dir, "bin")); !os.IsNotExist(err) {
			t.Errorf("building %s with a broken manifest made bin: %v", folder, err)
		}
	}
}

// A go.mod that requires only the SDK, without go.sum, as a new plugin's first go.mod often is, fails go build with
// go's own advice; the build tool says to run go mod tidy, and after it the plugin builds.
func TestTheBuildToolSaysToRunGoModTidy(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "probe")
	if err := copyProbe(dir); err != nil {
		t.Fatal(err)
	}
	sdk, _ := filepath.Abs(filepath.Join("..", "sdk"))
	mod := "module probe\nrequire github.com/grodt-app/grodt/sdk v1.0.0\nreplace github.com/grodt-app/grodt/sdk => " + sdk + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "go.sum")); err != nil {
		t.Fatal(err)
	}
	out, err := buildPlugin(dir)
	if want := "go.mod and go.sum are not tidy: run `go mod tidy` in " + dir + ", then build again"; err == nil || !strings.Contains(out, want) {
		t.Fatalf("building without go mod tidy = %v:\n%s\nwant a failure with %q", err, out, want)
	}

	tidy := exec.Command("go", "mod", "tidy")
	tidy.Dir = dir
	if b, err := tidy.CombinedOutput(); err != nil {
		t.Fatalf("go mod tidy: %v\n%s", err, b)
	}
	if out, err := buildPlugin(dir); err != nil {
		t.Fatalf("building after go mod tidy: %v\n%s", err, out)
	}
}
