package acceptance

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
)

// A view with no nodes, such as an account panel's on an account it has nothing to say about, is answered as an
// empty list of nodes, which the web app does not draw: the SDK sends a view whose nodes are nil as none.
func TestAViewWithNoNodesIsAnsweredWithAnEmptyList(t *testing.T) {
	t.Parallel()
	_, c, folder := viewsSetUp(t)
	viewMode(t, folder, "panel", "none")
	out := apitest.Must[json.RawMessage](c, "POST", "/api/v1/plugins/probe/views/panel", map[string]any{"params": nil}, http.StatusOK)
	if !sameJSON(t, out, []byte(`{"nodes":[]}`)) {
		t.Errorf("a view with no nodes = %s, want 200 {\"nodes\":[]}", out)
	}
}
