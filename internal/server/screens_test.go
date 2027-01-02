package server

import (
	"context"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/fx"
)

// screenTestServer is the whole server on the fixtures, with the fixed clock and no market-data plugin, in demo mode
// or not.
func screenTestServer(t *testing.T, demo bool) *Server {
	t.Helper()
	d := dbtest.Seed(t)
	s, err := New(Config{Version: "0.0.0-test", DB: d, FX: &fx.Job{DB: d}, Now: func() time.Time { return fixedNow }, Demo: demo})
	if err != nil {
		t.Fatalf("starting the server: %v", err)
	}
	if err := s.jobs.Declare(context.Background()); err != nil {
		t.Fatalf("declaring the jobs: %v", err)
	}
	return s
}

// TestDemoHidesTheNoProviderNoticeOnHomeAndWealth checks that Home and Wealth ask for no market-data provider only
// outside the demo: in the demo the seed wrote the prices.
func TestDemoHidesTheNoProviderNoticeOnHomeAndWealth(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		demo bool
		want bool
	}{
		{"not the demo", false, true},
		{"the demo", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := screenTestServer(t, c.demo)
			home, e := getAs[api.HomeScreen](t, s.getHomeScreen, adamIn("EUR"), "/api/v1/screens/home")
			if e != nil {
				t.Fatalf("the Home screen = %+v, want 200", e)
			}
			if home.NoProvider != c.want {
				t.Errorf("Home noProvider = %v with Demo %v, want %v", home.NoProvider, c.demo, c.want)
			}
			wealth, e := getAs[api.WealthScreen](t, s.getWealthScreen, adamIn("EUR"), "/api/v1/screens/wealth")
			if e != nil {
				t.Fatalf("the Wealth screen = %+v, want 200", e)
			}
			if wealth.NoProvider != c.want {
				t.Errorf("Wealth noProvider = %v with Demo %v, want %v", wealth.NoProvider, c.demo, c.want)
			}
		})
	}
}
