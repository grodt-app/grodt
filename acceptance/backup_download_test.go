package acceptance

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A user downloads a file of the local folder with their password: a wrong one is refused, and a name that is not a
// backup's or is not there is 404.
func TestAUserDownloadsABackupFromTheLocalFolder(t *testing.T) {
	t.Parallel()
	dir := withBackupDir(t)
	_, c := start(t)
	apitest.RunBackup(t, c)
	names := backupFiles(t, dir)
	if len(names) == 0 {
		t.Fatalf("the local folder %s holds no backup", dir)
	}
	name := names[0]

	c.WantError(t, "POST", "/api/v1/backup/download", api.BackupDownload{Name: name, Password: "not-the-password"},
		http.StatusUnprocessableEntity, "validation_failed", "password")

	for _, bad := range []string{"../x", "grodt-backup-20000101T000000Z.db.gz"} {
		status, _, e := apitest.Call[api.BackupDownload](c, "POST", "/api/v1/backup/download",
			api.BackupDownload{Name: bad, Password: apitest.Password})
		apitest.Equal(t, bad, status, http.StatusNotFound)
		apitest.Equal(t, bad+"'s code", e.Code, "not_found")
	}

	status, header, body := apitest.PostDownload(t, c, api.BackupDownload{Name: name, Password: apitest.Password})
	if status != http.StatusOK {
		t.Fatalf("the right password = %d %s, want 200", status, body)
	}
	apitest.Equal(t, "Content-Disposition", header.Get("Content-Disposition"), `attachment; filename="`+name+`"`)
	if os.Getenv("GRODT_IMAGE") != "" {
		// The image writes the file as its own user, mode 0600, so this test cannot read it back: it checks the
		// length and that the answer is a gzip file.
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if int64(len(body)) != info.Size() {
			t.Errorf("the answer is %d bytes, want the file's %d", len(body), info.Size())
		}
		if !bytes.HasPrefix(body, []byte{0x1f, 0x8b}) {
			t.Errorf("the answer does not start with gzip's 1f 8b")
		}
	} else {
		want, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(body, want) {
			t.Errorf("the answer is %d bytes, want the file's %d", len(body), len(want))
		}
	}
}
