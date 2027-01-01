package auth_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Every password re-check counts with the login failures of the user's name, as a login does: five wrong ones at one
// route refuse the sixth, and the right password of a login from the same address too.
// measures time: the limit is counted per real minute
func TestAWrongPasswordReCheckCountsAsALoginFailure(t *testing.T) {
	t.Parallel()
	apitest.InOneWindow(t)
	dir := t.TempDir()
	_, c := apitest.Start(t, func(config *apitest.Config) { config.BackupDir = dir })
	name := "grodt-backup-20261129T033000Z.db.gz" // a name of the backup folder's shape; the re-check is answered before the file is read
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := range 5 {
		status, _, body := apitest.PostDownload(t, c, api.BackupDownload{Name: name, Password: "not-the-password"})
		var e apitest.ErrorBody
		if err := json.Unmarshal(body, &e); err != nil || status != http.StatusUnprocessableEntity || e.Error.Fields["password"] != "This is not your password." {
			t.Fatalf("wrong re-check %d = %d %s, want 422 on password", i+1, status, body)
		}
	}
	status, header, body := apitest.PostDownload(t, c, api.BackupDownload{Name: name, Password: "not-the-password"})
	var e apitest.ErrorBody
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("decoding the %d answer: %v", status, err)
	}
	retryAfter, err := strconv.Atoi(header.Get("Retry-After"))
	if status != http.StatusTooManyRequests || e.Error.Code != "rate_limited" || err != nil || retryAfter < 1 || retryAfter > 60 {
		t.Errorf("a sixth wrong re-check = %d %+v with Retry-After %q, want 429 rate_limited within the minute", status, e, header.Get("Retry-After"))
	}
	// The user's name has used up its login failures from this address.
	status, e = apitest.Login(c, "Adam", apitest.Password)
	apitest.CheckRateLimited(t, c, "the right password of a login after five wrong re-checks", status, e)
}
