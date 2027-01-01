package installs

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

// MaxUnpacked is the most an archive may unpack to: 512 MiB.
const MaxUnpacked = 512 << 20

// MaxEntries is the most entries an archive may hold.
const MaxEntries = 10000

// Marker is the empty file in a plugin's folder in the cache that says the server's sync put it there, so that a folder
// someone copied by hand is left alone.
const Marker = ".grodt-install"

// The prefixes of the cache's dot folders: an unpack's staging folder, the folder it replaces, and a download's file.
const (
	stagingPrefix  = ".staging-"
	oldPrefix      = ".old-"
	downloadPrefix = ".download-"
)

// maxManifest is the largest manifest a plugin archive may hold: 1 MiB.
const maxManifest = 1 << 20

// maxStream is the most the decompressed stream may be: the files plus the tar's own headers.
const maxStream = MaxUnpacked + 64<<20

// errStreamLimit says an archive's decompressed stream went past maxStream.
var errStreamLimit = errors.New("the archive's stream is past its limit")

// streamReader reads at most the bytes left of r; a read past that fails with errStreamLimit.
type streamReader struct {
	r    io.Reader
	left int64
}

func (s *streamReader) Read(p []byte) (int, error) {
	if s.left <= 0 {
		var b [1]byte
		n, err := s.r.Read(b[:])
		if n > 0 {
			return 0, errStreamLimit
		}
		return 0, err
	}
	if int64(len(p)) > s.left {
		p = p[:s.left]
	}
	n, err := s.r.Read(p)
	s.left -= int64(n)
	return n, err
}

// archiveReadError maps a read failure of an archive to tooLargeMsg for the stream limit, and notArchiveMsg for
// anything else.
func archiveReadError(err error) error {
	if errors.Is(err, errStreamLimit) {
		return &Error{Message: tooLargeMsg}
	}
	return &Error{Message: notArchiveMsg}
}

// The failures of an archive that is not a plugin's, with the message the server shows the user.
const (
	notArchiveMsg       = "Not a plugin archive: it is not a gzip-compressed tar."
	notOneFolderMsg     = "Not a plugin archive: it holds more than one folder."
	tooLargeMsg         = "Not a plugin archive: it is larger than 512 MB unpacked."
	noManifestMsg       = "Not a plugin archive: it has no grodt-plugin.yaml."
	manifestTooLargeMsg = "Not a plugin archive: grodt-plugin.yaml is larger than 1 MB."
)

// Contents is what a checked archive holds: the plugin's id, the manifest read from it and the manifest's bytes.
type Contents struct {
	ID            string
	Manifest      *sdk.Manifest
	ManifestBytes []byte
}

// Check says whether the file archive holds one plugin's folder for platform, a "goos-goarch" such as
// "linux-arm64", and returns its id, manifest and manifest's bytes. It reads the file as a gzip-compressed tar, and
// refuses a link or a special file, a name outside the plugin's folder, more than one folder, a regular file held
// twice, more than MaxEntries entries (counting the folders an entry's path implies) or MaxUnpacked bytes unpacked, a
// stream larger than MaxUnpacked plus 64 MiB, a missing or invalid manifest (grodt-plugin.yaml, or manifest.json for a
// plugin built before it), one larger than 1 MB, a manifest that needs a newer Grodt than version, and a missing binary
// for platform.
func Check(archive, platform, version string) (Contents, error) {
	f, err := os.Open(archive)
	if err != nil {
		return Contents{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Contents{}, &Error{Message: notArchiveMsg}
	}
	defer gz.Close()

	var (
		id            string
		manifestBytes []byte
		manifestName  string // the manifest's entry name in the archive, grodt-plugin.yaml or manifest.json
		hasBinary     bool
		entries       int
		size          int64
		folders       = map[string]bool{} // folders counted already, as entries or as parents
		files         = map[string]bool{} // regular files seen, by cleaned name
	)
	tr := tar.NewReader(&streamReader{r: gz, left: maxStream})
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Contents{}, archiveReadError(err)
		}
		name := hdr.Name
		if hdr.Typeflag != tar.TypeDir && hdr.Typeflag != tar.TypeReg {
			return Contents{}, &Error{Message: fmt.Sprintf("Not a plugin archive: %s is a link or a special file.", name)}
		}
		clean := path.Clean(name)
		entries++
		if entries > MaxEntries {
			return Contents{}, &Error{Message: tooLargeMsg}
		}
		if hdr.Typeflag == tar.TypeDir && clean == "." {
			// tar -C folder -czf x.tar.gz . starts with ./, which is no folder of the archive.
			continue
		}
		if path.IsAbs(name) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || hasParentElement(name) {
			return Contents{}, &Error{Message: fmt.Sprintf("Not a plugin archive: %s is outside the plugin's folder.", name)}
		}
		top, rest, _ := strings.Cut(clean, "/")
		if hdr.Typeflag == tar.TypeReg && rest == "" {
			return Contents{}, &Error{Message: notOneFolderMsg} // a file at the top level is no folder
		}
		if id == "" {
			id = top
		} else if top != id {
			return Contents{}, &Error{Message: notOneFolderMsg}
		}
		if hdr.Typeflag == tar.TypeDir {
			folders[clean] = true
		}
		for parent := clean; ; {
			i := strings.LastIndexByte(parent, '/')
			if i < 0 {
				break
			}
			parent = parent[:i]
			if folders[parent] {
				break // a folder is recorded with all its own parents, so nothing above it is left to count
			}
			folders[parent] = true
			entries++
			if entries > MaxEntries {
				return Contents{}, &Error{Message: tooLargeMsg}
			}
		}
		if hdr.Typeflag == tar.TypeReg {
			if files[clean] {
				return Contents{}, &Error{Message: "Not a plugin archive: it holds " + clean + " twice."}
			}
			files[clean] = true
			if hdr.Size < 0 || hdr.Size > MaxUnpacked-size {
				return Contents{}, &Error{Message: tooLargeMsg}
			}
			size += hdr.Size
			switch clean {
			case id + "/" + manifest.File, id + "/" + manifest.LegacyFile:
				b, err := io.ReadAll(io.LimitReader(tr, maxManifest+1))
				if err != nil {
					return Contents{}, archiveReadError(err)
				}
				if len(b) > maxManifest {
					return Contents{}, &Error{Message: manifestTooLargeMsg}
				}
				// grodt-plugin.yaml wins when an archive holds both.
				if clean == id+"/"+manifest.File || manifestBytes == nil {
					manifestBytes = b
					manifestName = path.Base(clean)
				}
			case id + "/bin/" + platform:
				hasBinary = true
			}
		}
	}

	if manifestBytes == nil {
		return Contents{}, &Error{Message: noManifestMsg}
	}
	m, err := manifest.Read(id, manifestBytes)
	if err != nil {
		return Contents{}, &Error{Message: "Not a plugin archive: " + manifestName + ": " + err.Error()}
	}
	if err := plugins.MinVersionError(m, version); err != nil {
		return Contents{}, &Error{Message: err.Error()}
	}
	if !hasBinary {
		return Contents{}, &Error{Message: "No " + platform + " binary in this release."}
	}
	return Contents{ID: id, Manifest: m, ManifestBytes: manifestBytes}, nil
}

// hasParentElement says whether name has an element that is "..", which would leave the plugin's folder even when
// path.Clean hides it, as in a/../b.
func hasParentElement(name string) bool {
	for _, e := range strings.Split(name, "/") {
		if e == ".." {
			return true
		}
	}
	return false
}

// Unpack checks the archive as Check does, then unpacks it into cacheDir as the plugin's folder, replacing the folder
// already there. It returns what the archive holds and the absolute path of the unpacked folder. The archive goes into
// a staging folder, which the cache's scanner skips, and is moved into place only when it is whole: on any error the
// staging folder is removed and the plugin's folder is as it was.
func Unpack(archive, cacheDir, platform, version string) (Contents, string, error) {
	c, err := Check(archive, platform, version)
	if err != nil {
		return Contents{}, "", err
	}
	cacheDir, err = filepath.Abs(cacheDir)
	if err != nil {
		return Contents{}, "", err
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return Contents{}, "", err
	}
	staging, err := dotFolder(cacheDir, stagingPrefix)
	if err != nil {
		return Contents{}, "", err
	}
	if err := os.Mkdir(staging, 0o755); err != nil {
		return Contents{}, "", err
	}
	// fail removes the staging folder, leaving the cache with the plugin's folder it had.
	fail := func(err error) (Contents, string, error) {
		os.RemoveAll(staging)
		return Contents{}, "", err
	}

	dest := filepath.Join(staging, c.ID)
	if err := extract(archive, dest, c.ID); err != nil {
		return fail(err)
	}
	target := filepath.Join(cacheDir, c.ID)
	old := ""
	if _, err := os.Lstat(target); err == nil {
		if old, err = dotFolder(cacheDir, oldPrefix); err != nil {
			return fail(err)
		}
		if err := os.Rename(target, old); err != nil {
			return fail(err)
		}
	} else if !os.IsNotExist(err) {
		return fail(err)
	}
	if err := os.Rename(dest, target); err != nil {
		if old != "" {
			os.Rename(old, target) // put the old copy back
		}
		return fail(err)
	}
	os.RemoveAll(staging)
	if old != "" {
		os.RemoveAll(old)
	}
	return c, target, nil
}

// Place checks the archive as Check does, unpacks it into cacheDir as the plugin's folder, writes Marker in the folder
// and returns the folder's absolute path and the revision a scan of the cache gives it. On any failure it leaves no
// folder behind: one it unpacked is removed.
func Place(archive, cacheDir, platform, version string) (dir, revision string, err error) {
	if _, dir, err = Unpack(archive, cacheDir, platform, version); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(filepath.Join(dir, Marker), nil, 0o644); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	if revision, err = plugins.FolderRevision(dir); err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return dir, revision, nil
}

// Sweep removes every folder in the plugin cache that the sync put there and that is no longer installed, and every dot
// folder or download an unpack left more than an hour before now. The caller holds the lock an unpack holds, so that it
// removes no folder that an install is unpacking.
func Sweep(cacheDir string, installed map[string]bool, now time.Time) error {
	entries, err := os.ReadDir(cacheDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		dir := filepath.Join(cacheDir, name)
		if strings.HasPrefix(name, ".") {
			if !strings.HasPrefix(name, stagingPrefix) && !strings.HasPrefix(name, oldPrefix) &&
				!strings.HasPrefix(name, downloadPrefix) {
				continue
			}
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
				os.RemoveAll(dir)
			}
			continue
		}
		if !e.IsDir() || installed[name] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, Marker)); err != nil {
			continue // someone put it there by hand
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		slog.Info("a plugin no longer installed was removed from the plugin cache", "plugin", name)
	}
	return nil
}

// extract unpacks the checked archive's plugin folder id into dest.
func extract(archive, dest, id string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return &Error{Message: notArchiveMsg}
	}
	defer gz.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	tr := tar.NewReader(&streamReader{r: gz, left: maxStream})
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return archiveReadError(err)
		}
		clean := path.Clean(hdr.Name)
		if hdr.Typeflag == tar.TypeDir && clean == "." {
			continue // tar -C folder -czf x.tar.gz . starts with ./
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(clean, id), "/")
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if hdr.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			continue // Check refused links and special files already
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if strings.HasPrefix(rel, "bin/") {
			mode = 0o755
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			if errors.Is(err, errStreamLimit) {
				return &Error{Message: tooLargeMsg}
			}
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		if err := os.Chmod(target, mode); err != nil { // the archive's modes are ignored, and so is the umask
			return err
		}
	}
	return nil
}

// dotFolder returns the path of a dot folder in dir, named prefix and 16 random hex digits. It does not create it.
func dotFolder(dir, prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(dir, prefix+hex.EncodeToString(b[:])), nil
}
