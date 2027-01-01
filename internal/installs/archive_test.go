package installs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// testEntry is one entry of an archive the tests build: a regular file, unless typ says otherwise.
type testEntry struct {
	name string
	typ  byte
	body []byte
	link string
}

// writeArchive builds a gzip-compressed tar of entries in a temporary folder and returns its path.
func writeArchive(t *testing.T, entries ...testEntry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "plugin.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Typeflag: typ, Mode: 0o644, Size: int64(len(e.body)), Linkname: e.link}
		if typ == tar.TypeDir {
			hdr.Mode = 0o755
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if len(e.body) > 0 {
			if _, err := tw.Write(e.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

// probeManifest is the manifest.json of the plugin probe at version, with the description the core's reader requires.
func probeManifest(version string) []byte {
	return []byte(`{"id":"probe","name":"Probe","version":"` + version + `","description":"The test plugin.","apiVersion":2}`)
}

// probeManifestYAML is the grodt-plugin.yaml of the plugin probe at version, with the description the core's reader
// requires.
func probeManifestYAML(version string) []byte {
	return []byte("id: probe\nname: Probe\nversion: \"" + version + "\"\ndescription: The test plugin.\napiVersion: 2\n")
}

// goodEntries are a plugin's folder with a manifest and binaries for linux-arm64 and linux-amd64, named from prefix.
func goodEntries(prefix, version string) []testEntry {
	return []testEntry{
		{name: prefix + "manifest.json", body: probeManifest(version)},
		{name: prefix + "bin/linux-arm64", body: []byte("arm64")},
		{name: prefix + "bin/linux-amd64", body: []byte("amd64")},
	}
}

// gzipped returns b compressed with gzip, as the bytes of a plugin archive begin.
func gzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// tooManyEntries are MaxEntries + 1 folders, one more than an archive may hold.
func tooManyEntries() []testEntry {
	entries := make([]testEntry, MaxEntries+1)
	for i := range entries {
		entries[i] = testEntry{name: "probe/d" + strconv.Itoa(i), typ: tar.TypeDir}
	}
	return entries
}

// tooLargeManifest are the entries of an archive whose manifest.json is one byte over 1 MB.
func tooLargeManifest() []testEntry {
	manifest := append([]byte(`{"id":"probe","name":"Probe","version":"1.0.0","description":"`), bytes.Repeat([]byte("x"), (1<<20)+1)...)
	return []testEntry{
		{name: "probe/manifest.json", body: manifest},
		{name: "probe/bin/linux-arm64", body: []byte("arm64")},
	}
}

// dotEntries are MaxEntries "./" folder entries.
func dotEntries() []testEntry {
	entries := make([]testEntry, MaxEntries)
	for i := range entries {
		entries[i] = testEntry{name: "./", typ: tar.TypeDir}
	}
	return entries
}

// deepEntries are five empty files with 2100 folder levels each, whose parent folders count past MaxEntries.
func deepEntries() []testEntry {
	var entries []testEntry
	for i := 0; i < 5; i++ {
		entries = append(entries, testEntry{name: "probe/" + strconv.Itoa(i) + "/" + strings.Repeat("a/", 2100) + "f"})
	}
	return entries
}

// sparseArchive is a plugin archive for probe on linux-arm64 with one sparse file whose header claims
// 9223372036854775807 bytes. Never unpack it.
const sparseArchive = "H4sIAAAAAAAC/+3WTU+DMBgHcM58CsJZS1teOk2WeNOT2UG9d1K1yyikBbNo/O52my+TZPEiZOr/d2n7AOmh/eehsfVcJZU0+k65lixcbYKfRr0iyzaj1x8pS8XHfFNnLM+LIKLBCDrXSuu3D/6n51iX8WncrK9BfBQbWSm/nL0tH5V1uja+wggl1FdK5W6tbtpt9epBRa2/N1Gz7O61If4F2eib96/4SwCHbXPwyVybZKlNtzqWtiqykfNPad7Pf5FS5H8MQ5w3/B4kIcnZTK4ulCyVHWaPPbn/7P8F7+WfcpYF0Qr5Hxzn0fnlNXGNtE6RSi5qO2Vhr6qNr9KQi93q+ldhum0fLszS3UdWyaXTT2p6wnmaCk7TYpJnQuQTKkJk7vD6vxt0j2/6P/v6L7CeC47+Pw6KPAIAAAAAAAAAAAAAAPwprxQEjGcAKAAA"

func TestCheck(t *testing.T) {
	sparse, err := base64.StdEncoding.DecodeString(sparseArchive)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		entries     []testEntry
		raw         []byte
		platform    string
		wantID      string
		wantVersion string
		want        string
	}{
		{name: "good", entries: goodEntries("probe/", "1.0.0"), wantID: "probe"},
		{name: "a grodt-plugin.yaml manifest", entries: []testEntry{
			{name: "probe/grodt-plugin.yaml", body: probeManifestYAML("1.0.0")},
			{name: "probe/bin/linux-arm64", body: []byte("arm64")},
		}, wantID: "probe", wantVersion: "1.0.0"},
		{name: "both manifests, the YAML one first", entries: []testEntry{
			{name: "probe/grodt-plugin.yaml", body: probeManifestYAML("2.0.0")},
			{name: "probe/manifest.json", body: probeManifest("1.0.0")},
			{name: "probe/bin/linux-arm64", body: []byte("arm64")},
		}, wantID: "probe", wantVersion: "2.0.0"},
		{name: "both manifests, the JSON one first", entries: []testEntry{
			{name: "probe/manifest.json", body: probeManifest("1.0.0")},
			{name: "probe/grodt-plugin.yaml", body: probeManifestYAML("2.0.0")},
			{name: "probe/bin/linux-arm64", body: []byte("arm64")},
		}, wantID: "probe", wantVersion: "2.0.0"},
		{name: "symlink", entries: []testEntry{
			{name: "probe/manifest.json", body: probeManifest("1.0.0")},
			{name: "probe/bin/linux-arm64", typ: tar.TypeSymlink, link: "/etc/passwd"},
		}, want: "Not a plugin archive: probe/bin/linux-arm64 is a link or a special file."},
		{name: "hard link", entries: []testEntry{
			{name: "probe/manifest.json", body: probeManifest("1.0.0")},
			{name: "probe/bin/linux-arm64", typ: tar.TypeLink, link: "probe/manifest.json"},
		}, want: "Not a plugin archive: probe/bin/linux-arm64 is a link or a special file."},
		{name: "parent folder", entries: []testEntry{
			{name: "../evil"},
		}, want: "Not a plugin archive: ../evil is outside the plugin's folder."},
		{name: "absolute name", entries: []testEntry{
			{name: "/etc/passwd"},
		}, want: "Not a plugin archive: /etc/passwd is outside the plugin's folder."},
		{name: "out through the folder", entries: []testEntry{
			{name: "probe/../../x"},
		}, want: "Not a plugin archive: probe/../../x is outside the plugin's folder."},
		{name: "two folders", entries: []testEntry{
			{name: "probe/manifest.json", body: probeManifest("1.0.0")},
			{name: "other/x", body: []byte("x")},
		}, want: "Not a plugin archive: it holds more than one folder."},
		{name: "top-level file", entries: []testEntry{
			{name: "README", body: []byte("hello")},
		}, want: "Not a plugin archive: it holds more than one folder."},
		{name: "no manifest", entries: []testEntry{
			{name: "probe/bin/linux-arm64", body: []byte("arm64")},
		}, want: "Not a plugin archive: it has no grodt-plugin.yaml."},
		{name: "another id", entries: []testEntry{
			{name: "probe/manifest.json", body: []byte(`{"id":"other","name":"Other","version":"1.0.0","description":"Another plugin.","apiVersion":2}`)},
			{name: "probe/bin/linux-arm64", body: []byte("arm64")},
		}, want: `Not a plugin archive: manifest.json: id: must equal the name of the plugin's folder, "probe"`},
		{name: "a manifest that needs a newer Grodt", entries: []testEntry{
			{name: "probe/manifest.json", body: []byte(`{"id":"probe","name":"Probe","version":"1.0.0","description":"The test plugin.","apiVersion":2,"minGrodtVersion":"999.0.0"}`)},
			{name: "probe/bin/linux-arm64", body: []byte("arm64")},
		}, want: "This plugin needs Grodt 999.0.0 or later; this is 0.1.0."},
		{name: "no binary for the platform", entries: []testEntry{
			{name: "probe/manifest.json", body: probeManifest("1.0.0")},
			{name: "probe/bin/linux-amd64", body: []byte("amd64")},
		}, platform: "linux-arm64", want: "No linux-arm64 binary in this release."},
		{name: "leading ./", entries: goodEntries("./probe/", "1.0.0"), wantID: "probe"},
		{name: "tar of the folder", entries: append([]testEntry{{name: "./", typ: tar.TypeDir}}, goodEntries("./probe/", "1.0.0")...), wantID: "probe"},
		{name: "file named .", entries: []testEntry{
			{name: ".", body: []byte("x")},
		}, want: "Not a plugin archive: . is outside the plugin's folder."},
		{name: "not a tar", raw: gzipped(t, []byte("not a tar")), want: "Not a plugin archive: it is not a gzip-compressed tar."},
		{name: "too many entries", entries: tooManyEntries(), want: "Not a plugin archive: it is larger than 512 MB unpacked."},
		{name: "manifest too large", entries: tooLargeManifest(), want: "Not a plugin archive: grodt-plugin.yaml is larger than 1 MB."},
		{name: "the manifest twice", entries: append(goodEntries("probe/", "1.0.0"), testEntry{
			name: "probe/manifest.json", body: probeManifest("2.0.0"),
		}), want: "Not a plugin archive: it holds probe/manifest.json twice."},
		{name: "a binary twice", entries: append(goodEntries("probe/", "1.0.0"), testEntry{
			name: "probe/bin/linux-arm64", body: []byte("other"),
		}), want: "Not a plugin archive: it holds probe/bin/linux-arm64 twice."},
		{name: "a folder twice", entries: append(goodEntries("probe/", "1.0.0"),
			testEntry{name: "probe/bin/", typ: tar.TypeDir},
			testEntry{name: "probe/bin/", typ: tar.TypeDir},
		), wantID: "probe"},
		{name: "too many dot entries", entries: append(goodEntries("probe/", "1.0.0"), dotEntries()...), want: "Not a plugin archive: it is larger than 512 MB unpacked."},
		{name: "too many parent folders", entries: append(goodEntries("probe/", "1.0.0"), deepEntries()...), want: "Not a plugin archive: it is larger than 512 MB unpacked."},
		{name: "a deeply named file", entries: append(goodEntries("probe/", "1.0.0"), testEntry{
			name: "probe/a/b/c/d/e.txt",
		}), wantID: "probe"},
		{name: "files in one deep folder", entries: append(goodEntries("probe/", "1.0.0"),
			testEntry{name: "probe/" + strings.Repeat("a/", 3000) + "1"},
			testEntry{name: "probe/" + strings.Repeat("a/", 3000) + "2"},
			testEntry{name: "probe/" + strings.Repeat("a/", 3000) + "3"},
		), wantID: "probe"},
		{name: "a sparse file", raw: sparse, want: "Not a plugin archive: it is larger than 512 MB unpacked."},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			platform := c.platform
			if platform == "" {
				platform = "linux-arm64"
			}
			p := filepath.Join(t.TempDir(), "plugin.tar.gz")
			if c.raw != nil {
				if err := os.WriteFile(p, c.raw, 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				p = writeArchive(t, c.entries...)
			}
			got, err := Check(p, platform, "0.1.0")
			if c.want != "" {
				if msg := errMessage(t, err); msg != c.want {
					t.Errorf("message = %q; want %q", msg, c.want)
				}
				return
			}
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if got.ID != c.wantID {
				t.Errorf("ID = %q; want %q", got.ID, c.wantID)
			}
			if got.Manifest == nil || got.Manifest.ID != c.wantID {
				t.Errorf("Manifest = %+v; want the manifest of %q", got.Manifest, c.wantID)
			}
			if c.wantVersion != "" && got.Manifest.Version != c.wantVersion {
				t.Errorf("Version = %q; want %q", got.Manifest.Version, c.wantVersion)
			}
			if len(got.ManifestBytes) == 0 {
				t.Error("ManifestBytes is empty")
			}
		})
	}
}

func TestStreamReaderLimit(t *testing.T) {
	for _, c := range []struct {
		name    string
		data    string
		wantErr bool
	}{
		{"at the limit", "abcd", false},
		{"one byte over", "abcde", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := io.ReadAll(&streamReader{r: strings.NewReader(c.data), left: 4})
			if c.wantErr {
				if !errors.Is(err, errStreamLimit) {
					t.Errorf("err = %v; want errStreamLimit", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ReadAll: %v", err)
			}
			if string(got) != c.data {
				t.Errorf("read %q; want %q", got, c.data)
			}
		})
	}
}

func TestCheckTooLarge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "plugin.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "probe/blob", Typeflag: tar.TypeReg, Mode: 0o644, Size: MaxUnpacked + 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(tw, zeros{}, MaxUnpacked+1); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = Check(p, "linux-arm64", "0.1.0")
	if msg := errMessage(t, err); msg != "Not a plugin archive: it is larger than 512 MB unpacked." {
		t.Errorf("message = %q; want the too-large message", msg)
	}
}

func TestUnpack(t *testing.T) {
	cases := []struct {
		name    string
		entries []testEntry
	}{
		{"good entries", goodEntries("probe/", "1.0.0")},
		{"a dot folder", append([]testEntry{{name: "./", typ: tar.TypeDir}}, goodEntries("./probe/", "1.0.0")...)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cache := t.TempDir()
			installed, dir, err := Unpack(writeArchive(t, c.entries...), cache, "linux-arm64", "0.1.0")
			if err != nil {
				t.Fatalf("Unpack: %v", err)
			}
			want := filepath.Join(cache, "probe")
			if dir != want {
				t.Errorf("folder = %q; want %q", dir, want)
			}
			if installed.ID != "probe" {
				t.Errorf("ID = %q; want probe", installed.ID)
			}
			assertMode(t, filepath.Join(dir, "manifest.json"), 0o644)
			assertMode(t, filepath.Join(dir, "bin", "linux-arm64"), 0o755)
			b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(b, []byte(`"version":"1.0.0"`)) {
				t.Errorf("manifest = %s; want version 1.0.0", b)
			}
			noDotFolders(t, cache)
		})
	}
}

func TestUnpackReplaces(t *testing.T) {
	cache := t.TempDir()
	if _, _, err := Unpack(writeArchive(t, goodEntries("probe/", "1.0.0")...), cache, "linux-arm64", "0.1.0"); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	next := append(goodEntries("probe/", "2.0.0"), testEntry{name: "probe/NEW", body: []byte("new")})
	if _, _, err := Unpack(writeArchive(t, next...), cache, "linux-arm64", "0.1.0"); err != nil {
		t.Fatalf("Unpack over the first: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(cache, "probe", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`"version":"2.0.0"`)) {
		t.Errorf("manifest = %s; want version 2.0.0", b)
	}
	if _, err := os.Stat(filepath.Join(cache, "probe", "NEW")); err != nil {
		t.Errorf("the new version's file is missing: %v", err)
	}
	noDotFolders(t, cache)
}

func TestUnpackBadArchive(t *testing.T) {
	cache := t.TempDir()
	if _, _, err := Unpack(writeArchive(t, goodEntries("probe/", "1.0.0")...), cache, "linux-arm64", "0.1.0"); err != nil {
		t.Fatalf("Unpack: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(cache, "probe", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}

	bad := writeArchive(t, []testEntry{
		{name: "probe/manifest.json", body: probeManifest("9.0.0")},
		{name: "probe/bin/linux-amd64", body: []byte("amd64")},
	}...)
	_, _, err = Unpack(bad, cache, "linux-arm64", "0.1.0")
	if msg := errMessage(t, err); msg != "No linux-arm64 binary in this release." {
		t.Errorf("message = %q; want the missing-binary message", msg)
	}
	after, err := os.ReadFile(filepath.Join(cache, "probe", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the installed manifest changed to %s; want %s", after, before)
	}
	noDotFolders(t, cache)
}

// assertMode says that path has permission bits want.
func assertMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s has mode %v; want %v", path, got, want)
	}
}

// noDotFolders says that dir holds no dot folder or file, as a staging or old copy would be.
func noDotFolders(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("%s is left in %s", e.Name(), dir)
		}
	}
}
