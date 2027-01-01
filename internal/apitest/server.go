package apitest

import (
	"context"
	"io/fs"
	"net/http/httptest"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/server"
	"github.com/grodt-app/grodt/web"
)

// Password is the password of every user Start and User make.
const Password = "password-for-tests"

// Config is the server's configuration, which Start's configure functions change, so that a test sets it without
// importing internal/server.
type Config = server.Config

// Server is an in-process Grodt on a fresh, migrated database of its own.
type Server struct {
	URL   string
	DB    *db.DB
	Grodt *server.Server
}

// Start starts a Grodt on a new migrated database, applies configure in order, and returns it with a client logged in
// as Adam, the first user. It does not start jobs, plugins or installs.
func Start(t testing.TB, configure ...func(*Config)) (*Server, *Client) {
	t.Helper()
	d := dbtest.Open(t)
	webApp, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		t.Fatal(err)
	}
	config := server.Config{Version: "0.0.0-test", WebApp: webApp, DB: d, FX: &fx.Job{DB: d}}
	for _, setup := range configure {
		setup(&config)
	}
	grodt, err := server.New(config)
	if err != nil {
		t.Fatalf("starting the server: %v", err)
	}
	ts := httptest.NewServer(grodt)
	t.Cleanup(ts.Close)
	if _, err := auth.CreateUser(context.Background(), d, "Adam", Password); err != nil {
		t.Fatalf("creating Adam: %v", err)
	}
	s := &Server{URL: ts.URL, DB: d, Grodt: grodt}
	return s, s.login(t, "Adam")
}

// User creates the user name with Password and returns a client logged in as them.
func (s *Server) User(t testing.TB, name string) *Client {
	t.Helper()
	if _, err := auth.CreateUser(context.Background(), s.DB, name, Password); err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	return s.login(t, name)
}

// StartJobs starts the core's jobs on s, and stops them when the test ends.
func (s *Server) StartJobs(t testing.TB) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := s.Grodt.StartJobs(ctx); err != nil {
		t.Fatalf("starting jobs: %v", err)
	}
}

// login returns a client of s logged in as name, whose password is Password.
func (s *Server) login(t testing.TB, name string) *Client {
	t.Helper()
	c := NewClient(t, s.URL)
	Must[api.Me](c, "POST", "/api/v1/session", api.LoginRequest{Username: name, Password: Password}, 201)
	return c
}
