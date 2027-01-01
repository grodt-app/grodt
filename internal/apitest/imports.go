package apitest

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
)

// Import posts file, a tiny CSV with a deposit, to imports for accountID as the user of c, using the mapping preview
// guesses for it.
func Import(t testing.TB, c *Client, accountID, file string) {
	t.Helper()
	preview := Must[api.ImportPreview](c, "POST", "/api/v1/imports/preview",
		api.ImportRequest{AccountID: accountID, File: file}, http.StatusOK)
	Must[api.ImportAnswer](c, "POST", "/api/v1/imports",
		api.ImportRequest{AccountID: accountID, File: file, Mapping: &preview.Mapping}, http.StatusCreated)
}
