package backup_test

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The confirmed passphrase is shown again, with the user's own password.
func TestThePassphraseIsShownAgainWithThePassword(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	passphrase := apitest.MustSetPassphrase(t, c)
	revealed := apitest.Must[api.BackupPassphraseRevealed](c, "POST", "/api/v1/backup/passphrase/reveal",
		api.BackupPassphraseReveal{Password: apitest.Password}, http.StatusOK)
	if got := c.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("the reveal answer's Cache-Control = %q, want %q: it holds the passphrase", got, "no-store")
	}
	if revealed.Passphrase != passphrase {
		t.Errorf("the revealed passphrase = %q, want the confirmed one", revealed.Passphrase)
	}
	if revealed.ConfirmedAt == nil {
		t.Error("the revealed passphrase's confirmedAt = nil, want when it was confirmed")
	}
}

// The generated passphrase is not cached: it is answered once, and no cache or proxy may keep it.
func TestTheGeneratedPassphraseIsNotCached(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	apitest.Must[api.BackupPassphraseGenerated](c, "POST", "/api/v1/backup/passphrase",
		api.BackupPassphraseGenerate{Password: apitest.Password}, http.StatusOK)
	if got := c.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("the generate answer's Cache-Control = %q, want %q: it holds the passphrase", got, "no-store")
	}
}

// A wrong password does not show the passphrase.
func TestRevealRefusesAWrongPassword(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	c.WantInvalid(t, "POST", "/api/v1/backup/passphrase/reveal", api.BackupPassphraseReveal{Password: "not it"},
		"password", "This is not your password.")
}

// With no passphrase set, there is nothing to show.
func TestRevealWithNoPassphrase(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	c.WantError(t, "POST", "/api/v1/backup/passphrase/reveal", api.BackupPassphraseReveal{Password: apitest.Password},
		http.StatusConflict, "conflict", "", "No passphrase is set.")
}

// A pending passphrase is never shown again.
func TestAPendingPassphraseIsNotShown(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	apitest.Must[api.BackupPassphraseGenerated](c, "POST", "/api/v1/backup/passphrase",
		api.BackupPassphraseGenerate{Password: apitest.Password}, http.StatusOK)
	c.WantError(t, "POST", "/api/v1/backup/passphrase/reveal", api.BackupPassphraseReveal{Password: apitest.Password},
		http.StatusConflict, "conflict", "", "No passphrase is set.")
}
