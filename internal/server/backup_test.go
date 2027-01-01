package server

import (
	"errors"
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/backup"
)

func TestDownloadError(t *testing.T) {
	t.Parallel()
	other := errors.New("the disk went away")
	for _, c := range []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{"a name that is not a Grodt backup's", backup.ErrNoBackup, http.StatusNotFound, "not_found", noSuchBackup},
		{"a plain backup once a passphrase is set", backup.ErrNotSealed, http.StatusConflict, "conflict", noPassphrase},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, ok := downloadError(c.err).(*apiError)
			if !ok || e.status != c.status || e.detail.Code != c.code || e.detail.Message != c.message {
				t.Errorf("downloadError(%v) = %+v, want %d %s %q", c.err, e, c.status, c.code, c.message)
			}
		})
	}
	t.Run("another error is returned as it is", func(t *testing.T) {
		t.Parallel()
		if got := downloadError(other); got != other {
			t.Errorf("downloadError(%v) = %v, want the same error", other, got)
		}
	})
}
