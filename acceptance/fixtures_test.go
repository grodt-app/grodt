package acceptance

import (
	"net/http"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// start starts a server on a new data folder and sets it up with Adam, the first user, logging c in as them. It applies opts
// in order, and returns the server and the client.
func start(t *testing.T, opts ...startOption) (*server, *client) {
	t.Helper()
	srv := startServer(t, dbtest.New(t))
	c := apitest.NewClient(t, srv.URL)
	setUp(t, srv, c)
	for _, opt := range opts {
		opt(t, srv, c)
	}
	return srv, c
}

// startOption changes the server or the client start made, before the test goes on.
type startOption func(t *testing.T, srv *server, c *client)

// zone makes the user of c be in time zone z.
func zone(z string) startOption {
	return func(t *testing.T, _ *server, c *client) {
		apitest.SetTimeZone(t, c, z)
	}
}

// user creates the user name with apitest.Password and returns a client logged in as them.
func user(t *testing.T, srv *server, name string) *client {
	t.Helper()
	createUser(t, srv.DataDir, name, apitest.Password)
	return newClientAs(t, srv, name, apitest.Password)
}

// createUser runs `grodt create-user username` on the data folder dir with password on standard input, and fails the test
// unless it succeeds.
func createUser(t *testing.T, dir, username, password string) {
	t.Helper()
	out, errOut, err := runGrodtWithInput(t, dir, password+"\n", "create-user", username)
	if err != nil {
		t.Fatalf("grodt create-user %s: %v\nstdout: %s\nstderr: %s", username, err, out, errOut)
	}
	if strings.Contains(out+errOut, password) {
		t.Errorf("grodt create-user printed the password: %q %q", out, errOut)
	}
}

// newClientAs returns a client of srv logged in as username.
func newClientAs(t *testing.T, srv *server, username, password string) *client {
	t.Helper()
	c := apitest.NewClient(t, srv.URL)
	c.Want("POST", "/api/v1/session", api.LoginRequest{Username: username, Password: password}, http.StatusCreated)
	return c
}
