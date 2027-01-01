package acceptance

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// ownedResources says, for each kind of resource a user owns, how to make one: the function creates one as the user
// logged in on c and returns the addresses that name it, keyed by route path as `grodt routes` prints it (without the
// method), e.g. "/api/v1/brokerages/{id}": "/api/v1/brokerages/0199...". Every route whose path takes a parameter
// needs a kind here that names it; see README.md.
var ownedResources = map[string]func(t *testing.T, srv *server, c *client) map[string]string{
	"brokerage": func(t *testing.T, srv *server, c *client) map[string]string {
		// It has an account, so that a delete of it would be refused rather than done.
		b := apitest.AddBrokerage(t, c, "Broker")
		apitest.AddAccount(t, c, b, "Held", "EUR")
		// Its screen values it today in the home currency.
		c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR"), TimeZone: new("Europe/Budapest")}, http.StatusOK)
		return map[string]string{"/api/v1/brokerages/{id}": "/api/v1/brokerages/" + b.ID.String(),
			"/api/v1/screens/brokerage/{id}": "/api/v1/screens/brokerage/" + b.ID.String()}
	},
	"account": func(t *testing.T, srv *server, c *client) map[string]string {
		a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Bank"), "Savings", "EUR")
		return map[string]string{"/api/v1/accounts/{id}": "/api/v1/accounts/" + a.ID.String(),
			"/api/v1/screens/account/{id}": "/api/v1/screens/account/" + a.ID.String()}
	},
	"portfolio": func(t *testing.T, srv *server, c *client) map[string]string {
		p := apitest.AddPortfolio(t, c, "Savings", "EUR")
		return map[string]string{"/api/v1/portfolios/{id}": "/api/v1/portfolios/" + p.ID.String(),
			"/api/v1/screens/portfolio/{id}": "/api/v1/screens/portfolio/" + p.ID.String()}
	},
	"plan line": func(t *testing.T, srv *server, c *client) map[string]string {
		line := apitest.AddPlanLine(t, c, nil, "100", "EUR", "monthly")
		return map[string]string{"/api/v1/plan-lines/{id}": "/api/v1/plan-lines/" + line.ID.String()}
	},
	"transaction": func(t *testing.T, srv *server, c *client) map[string]string {
		a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Ledger bank"), "Cash", "EUR")
		tx := apitest.PostTransaction(t, c, apitest.DepositBody(a, apitest.SetTimeZone(t, c, "Europe/Budapest"), "10", "EUR"))
		return map[string]string{"/api/v1/transactions/{id}": "/api/v1/transactions/" + tx.ID,
			"/api/v1/screens/transaction/{id}": "/api/v1/screens/transaction/" + tx.ID}
	},
	// Instruments are shared; another user reaches one only once their own ledger has used it.
	"instrument": func(t *testing.T, srv *server, c *client) map[string]string {
		a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Trading bank"), "Shares", "EUR")
		i := addInstrument(t, srv, "equity", "ISO", "XETR", "EUR", "Only Adam's")
		apitest.PostTransaction(t, c, apitest.Trade("buy", a, nil, apitest.SetTimeZone(t, c, "Europe/Budapest"), i, "1", "1", "external"))
		split := apitest.Must[api.Split](c, "POST", "/api/v1/instruments/"+i+"/splits",
			api.SplitWrite{Date: "2024-06-10", NewUnits: 2, OldUnits: 1}, http.StatusCreated)
		return map[string]string{"/api/v1/instruments/{id}": "/api/v1/instruments/" + i,
			"/api/v1/instruments/{id}/quotes":        "/api/v1/instruments/" + i + "/quotes",
			"/api/v1/instruments/{id}/hidden":        "/api/v1/instruments/" + i + "/hidden",
			"/api/v1/instruments/{id}/splits":        "/api/v1/instruments/" + i + "/splits",
			"/api/v1/splits/{id}":                    "/api/v1/splits/" + split.ID.String(),
			"/api/v1/splits/{id}/fix":                "/api/v1/splits/" + split.ID.String() + "/fix",
			"/api/v1/splits/{id}/keep":               "/api/v1/splits/" + split.ID.String() + "/keep",
			"/api/v1/holdings/{instrumentId}":        "/api/v1/holdings/" + i + "?accountId=" + a.ID.String(),
			"/api/v1/screens/holding/{instrumentId}": "/api/v1/screens/holding/" + i + "?accountId=" + a.ID.String()}
	},
}

// sharedRoutes take a parameter that names something all users share, not a resource one of them owns, so the
// isolation test does not probe them: a plugin id names a folder of the plugin folder, a job id a job every
// instance declares, a backup destination id one of the installation, and an install's id the plugin whose install it
// names, which every user reaches. That one user's enabling is theirs alone is
// tested in plugins_test.go, that one user's runs of a job are theirs alone in jobs_test.go, that every user reaches
// a plugin's settings in settings_test.go, that each user reaches only their own my-settings in
// user_settings_test.go, and a backup destination's Test in backup_settings_test.go.
var sharedRoutes = []string{"/api/v1/plugins/{id}/enable", "/api/v1/plugins/{id}/disable", "/api/v1/plugins/{id}/routes/{route}",
	"/api/v1/plugins/{id}/settings", "/api/v1/plugins/{id}/my-settings",
	"/api/v1/plugins/{id}/views/{view}", "/api/v1/plugins/{id}/actions/{action}",
	"/api/v1/jobs/{id}/runs", "/api/v1/jobs/{id}/run", "/api/v1/backup/locations/{id}",
	"/api/v1/backup/locations/{id}/test",
	"/api/v1/plugin-installs/{id}/releases", "/api/v1/plugin-installs/{id}/preview",
	"/api/v1/plugin-installs/{id}/update", "/api/v1/plugin-installs/{id}/token",
	"/api/v1/plugin-installs/{id}/data", "/api/v1/plugin-installs/{id}"}

type probe struct{ method, address string }

// allMethods are the methods of a route whose line in `grodt routes` names none.
var allMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

// routeLine is one line of `grodt routes`: who may call it, its pattern, and the one method its line names, if any.
type routeLine struct{ access, method, pattern string }

// routesOf parses the output of `grodt routes`.
func routesOf(routes string) []routeLine {
	var out []routeLine
	for _, line := range strings.Split(strings.TrimSpace(routes), "\n") {
		// Who may call it, then the pattern: an optional method and a path.
		f := strings.Fields(line)
		r := routeLine{access: f[0], pattern: f[len(f)-1]}
		if len(f) == 3 {
			r.method = f[1]
		}
		out = append(out, r)
	}
	return out
}

// methods returns the methods of r: the one its line names, or every one.
func (r routeLine) methods() []string {
	if r.method == "" {
		return allMethods
	}
	return []string{r.method}
}

// address is r's pattern with every parameter replaced by value, and query appended. {$} only anchors the end.
func (r routeLine) address(value, query string) string {
	p := strings.ReplaceAll(r.pattern, "{$}", "")
	for {
		start := strings.Index(p, "{")
		if start < 0 {
			break
		}
		end := strings.Index(p[start:], "}")
		if end < 0 {
			break
		}
		p = p[:start] + value + p[start+end+1:]
	}
	return p + query
}

// queryOf is address's query, with its "?", or "" for none.
func queryOf(address string) string {
	if i := strings.IndexByte(address, '?'); i >= 0 {
		return address[i:]
	}
	return ""
}

// isolationProbes returns a request for every method of every route of routes (the output of `grodt routes`) whose
// path takes a parameter, to the address that addresses gives for that path. missing lists the routes whose path
// addresses does not name.
func isolationProbes(routes string, addresses map[string]string) (probes []probe, missing []string) {
	for _, r := range routesOf(routes) {
		if !strings.Contains(strings.ReplaceAll(r.pattern, "{$}", ""), "{") || slices.Contains(sharedRoutes, r.pattern) {
			continue
		}
		address, ok := addresses[r.pattern]
		if !ok {
			missing = append(missing, strings.TrimSpace(r.method+" "+r.pattern))
			continue
		}
		for _, m := range r.methods() {
			probes = append(probes, probe{m, address})
		}
	}
	return probes, missing
}

// Every route that takes an id answers another user's id as if it did not exist (decision 10, api.md's Errors).
func TestNoUserReachesAnotherUsersResourceByItsId(t *testing.T) {
	t.Parallel()
	routes, err := runGrodt(t, "", "routes")
	if err != nil {
		t.Fatalf("grodt routes: %v\n%s", err, routes)
	}
	srv, adam := start(t)
	addresses := map[string]string{}
	for _, create := range ownedResources {
		for path, address := range create(t, srv, adam) {
			addresses[path] = address
		}
	}
	probes, missing := isolationProbes(routes, addresses)
	for _, route := range missing {
		t.Errorf("route %s takes a parameter, but no kind in ownedResources names it; register one (see acceptance/README.md)", route)
	}
	// A parameter that is not an id names nothing: the owner's own request answers not_found too, not a 500 or a 400.
	for _, r := range routesOf(routes) {
		address, ok := addresses[r.pattern]
		if !ok {
			continue // isolationProbes has reported it missing
		}
		for _, m := range r.methods() {
			var body any
			if m != "GET" {
				body = map[string]any{}
			}
			adam.WantError(t, m, r.address("not-an-id", queryOf(address)), body, http.StatusNotFound, "not_found", "")
		}
	}
	// No route a user may call answers without a session.
	anon := apitest.NewClient(t, srv.URL)
	for _, r := range routesOf(routes) {
		if r.access != "user" {
			continue
		}
		for _, m := range r.methods() {
			anon.WantError(t, m, r.address("not-an-id", ""), nil, http.StatusUnauthorized, "unauthenticated", "")
		}
	}

	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := apitest.NewClient(t, srv.URL)
	if status, _ := apitest.Login(eve, "Eve", "eve-password-for-tests"); status != http.StatusCreated {
		t.Fatalf("login as Eve = %d", status)
	}
	// A scope filter naming another user's account or portfolio is not found on the routes that take one: the holdings,
	// transactions and cash routes check every scope id through checkScope, and answer 404 on the field of the id
	// that is not the user's.
	scopeAccount := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Isolation bank"), "Isolation", "EUR")
	scopePortfolio := apitest.AddPortfolio(t, adam, "Isolation", "EUR")
	eveToday := apitest.SetTimeZone(t, eve, "Europe/Budapest")
	eveAccount := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Eve's bank"), "Eve's", "EUR")
	eveInstrument := addInstrument(t, srv, "isolation", "EVEISO", "", "EUR", "Only Eve's")
	apitest.PostTransaction(t, eve, apitest.Trade("buy", eveAccount, nil, eveToday, eveInstrument, "1", "1", "external"))
	for _, scope := range []struct{ name, id string }{
		{"accountId", scopeAccount.ID.String()}, {"portfolioId", scopePortfolio.ID.String()},
	} {
		for _, path := range []string{"/api/v1/holdings", "/api/v1/holdings/" + eveInstrument, "/api/v1/screens/holding/" + eveInstrument,
			"/api/v1/transactions", "/api/v1/cash"} {
			eve.WantError(t, "GET", path+"?"+scope.name+"="+scope.id, nil, http.StatusNotFound, "not_found", scope.name)
		}
	}
	for _, p := range probes {
		var body any
		if p.method != "GET" {
			body = map[string]any{}
		}
		eve.WantError(t, p.method, p.address, body, http.StatusNotFound, "not_found", "")
	}
	// The addresses are real, and Eve's writes changed nothing: Adam still reads each one that can be read.
	for _, p := range probes {
		if p.method == "GET" {
			adam.Want("GET", p.address, nil, http.StatusOK)
		}
	}
	t.Logf("probed %d requests to %d addresses of another user", len(probes), len(addresses))
}

// The isolation test has teeth: a route with a parameter and no registered kind fails it.
func TestIsolationProbesNeedAnAddressForEveryRouteWithAParameter(t *testing.T) {
	t.Parallel()
	routes := "anyone  GET /api/v1/meta\nuser    GET /api/v1/things/{id}\nuser    /api/v1/things/{id}/notes/{note}\nanyone  /{$}\n"
	probes, missing := isolationProbes(routes, nil)
	if want := []string{"GET /api/v1/things/{id}", "/api/v1/things/{id}/notes/{note}"}; len(probes) != 0 || !reflect.DeepEqual(missing, want) {
		t.Errorf("with no addresses: probes %v, missing %v; want none and %v", probes, missing, want)
	}
	probes, missing = isolationProbes(routes, map[string]string{
		"/api/v1/things/{id}": "/api/v1/things/1", "/api/v1/things/{id}/notes/{note}": "/api/v1/things/1/notes/2",
	})
	want := []probe{{"GET", "/api/v1/things/1"}}
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		want = append(want, probe{m, "/api/v1/things/1/notes/2"})
	}
	if len(missing) != 0 || !reflect.DeepEqual(probes, want) {
		t.Errorf("with every address: probes %v, missing %v; want %v and none", probes, missing, want)
	}
}
