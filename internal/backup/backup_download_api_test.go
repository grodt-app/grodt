package backup_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Once a passphrase is set, only a backup sealed with it can leave the server: a plain backup still in the folder is
// refused with 409 conflict, and a sealed one taken after downloads.
func TestAPlainBackupIsNotDownloadedOnceAPassphraseIsSet(t *testing.T) {
	t.Parallel()
	_, c, dir := start(t)
	plain := filepath.Base(mustBackUp(t, c, dir))
	apitest.MustSetPassphrase(t, c)

	status, raw, _, err := c.Send("POST", "/api/v1/backup/download", api.BackupDownload{Name: plain, Password: apitest.Password})
	if err != nil {
		t.Fatal(err)
	}
	var e apitest.ErrorBody
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatalf("decoding the %d answer: %v", status, err)
	}
	want := "This backup has no passphrase. Once a passphrase is set, only backups sealed with it can be downloaded."
	if status != http.StatusConflict || e.Error.Code != "conflict" || e.Error.Message != want {
		t.Errorf("a plain backup after a passphrase is set = %d %+v, want 409 conflict with %q", status, e, want)
	}

	sealed := apitest.MustBackUpSealed(t, c, dir)
	status, raw, _, err = c.Send("POST", "/api/v1/backup/download", api.BackupDownload{Name: filepath.Base(sealed), Password: apitest.Password})
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusOK {
		t.Fatalf("a sealed backup = %d %s, want 200", status, raw)
	}
	if want, err := os.ReadFile(sealed); err != nil {
		t.Fatal(err)
	} else if !bytes.Equal(raw, want) {
		t.Errorf("the answer is %d bytes, want the sealed file's %d", len(raw), len(want))
	}
}
