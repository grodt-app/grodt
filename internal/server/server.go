// Package server is the core's HTTP API and the web app's file server.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/installs"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/prices"
	"github.com/grodt-app/grodt/internal/updater"
)

// oldestClientVersion is the oldest client version this server supports. No client predates v1, so all are.
const oldestClientVersion = "0.0.0"

// Access says who may call a route.
type Access string

const (
	Anyone Access = "anyone"
	User   Access = "user" // a logged-in user
)

// Route is a registered pattern and who may call it.
type Route struct {
	Pattern string
	Access  Access
}

// Server is the handler for the whole server.
type Server struct {
	mux     *http.ServeMux
	routes  []Route
	origins *http.CrossOriginProtection
	// Proxies whose X-Forwarded-For and X-Forwarded-Proto are believed.
	trustedProxies []netip.Prefix
	// The lower-cased hostnames of the origins besides the server's own.
	hosts     []string
	hasher    *auth.Hasher     // the turns password hashes take; see auth.Hasher
	version   string           // this Grodt's, which a plugin's minGrodtVersion must not be above
	demo      bool             // the server of grodt demo, whose prices the demo wrote
	now       func() time.Time // the clock every handler and job reads; time.Now unless Config.Now set another
	db        *db.DB
	ledger    *ledger.Ledger
	backupDir string                          // the local folder, the built-in backup destination (BACKUP_DIR)
	found     atomic.Pointer[[]plugins.Found] // the newest scan of both roots, merged: the plugins Manager's
	host      *plugins.Host
	plugins   *plugins.Manager  // the plugin scans, the snapshot, the processes, the owners and the settings
	installs  *installs.Manager // the plugin cache and plugin_installs: the loop, the installs and what failed
	jobs      *jobs.Scheduler
	fx        *fx.Job
	prices    *prices.Job
	backup    *backup.Job
	reader    figures.Reader // the figures' reader, whose Memo holds the quote and rate series
	updater   updater.Client // the updater container, over its socket (Config.UpdaterSocket)
}

// InstallTimes is how the installs Manager brings the plugin cache in step with plugin_installs: its Times.
type InstallTimes = installs.Times

// Config is what New needs: who this server is, and where its data, plugins and backups are.
type Config struct {
	Version        string         // this Grodt's
	Origins        []string       // the allowed origins besides the server's own, such as "https://grodt.example.com"
	TrustedProxies []netip.Prefix // the proxies in front of it, from ParseTrustedProxies
	PluginsDir     string         // the plugin folder, only when there is one; RunPlugins runs the enabled plugins of it and the cache
	CacheDir       string         // the plugin cache
	BackupDir      string         // the local folder backups are stored in (BACKUP_DIR)
	WebApp         fs.FS          // the built web app, with index.html at its root
	DB             *db.DB
	TestJobs       string // a folder; adds the acceptance tests' jobs (see coreJobs); "" for none
	FX             *fx.Job
	GitHubURL      string           // the GitHub API releases are read from, or a test's fake
	InstallTimes   InstallTimes     // the install loop's times; the zero value means installs.DefaultTimes
	Now            func() time.Time // the clock every handler and job of the server reads; nil means time.Now
	UpdaterSocket  string           // the updater's socket; "" means "/updater/updater.sock"
	Demo           bool             // the server of grodt demo, whose prices the demo wrote: Home and Wealth ask for no market-data provider
}

// New returns the server.
func New(c Config) (*Server, error) {
	version, pluginsDir, instance := c.Version, c.PluginsDir, uuid.NewV7()
	socket := c.UpdaterSocket
	if socket == "" {
		socket = "/updater/updater.sock"
	}
	s := &Server{mux: http.NewServeMux(), origins: http.NewCrossOriginProtection(), trustedProxies: c.TrustedProxies,
		hasher: auth.NewHasher(auth.MaxHashes), version: version, demo: c.Demo, db: c.DB, ledger: ledger.New(c.DB),
		backupDir: c.BackupDir, fx: c.FX, updater: updater.Client{Socket: socket}}
	if c.Now != nil {
		s.now = c.Now
	} else {
		s.now = time.Now
	}
	if c.FX != nil && c.FX.Now == nil {
		c.FX.Now = s.now
	}
	s.ledger.Now = s.now
	s.reader = figures.Reader{DB: c.DB, Ledger: s.ledger, Memo: &figures.Memo{}, Value: s.valueKind, AssetClass: s.assetClass}
	methods := map[string]plugins.Method{"setting": typed(s.settingMethod), "take": typed(s.takeMethod),
		"enqueue": typed(s.enqueueMethod), "instrument": typed(s.instrumentMethod)}
	maps.Copy(methods, s.storageMethods())
	maps.Copy(methods, s.ledgerMethods())
	s.host = plugins.NewHost(methods)
	folderScanner := (*plugins.Scanner)(nil)
	if pluginsDir != "" {
		folderScanner = plugins.NewScanner(pluginsDir, "folder", version)
	}
	s.plugins = plugins.NewManager(plugins.Config{DB: c.DB, Host: s.host, Folder: folderScanner,
		Cache: plugins.NewScanner(c.CacheDir, "cache", version), Found: &s.found,
		Revisions: func(ctx context.Context) (map[string]string, error) { return s.installs.Revisions(ctx) },
		Installs:  s.pluginInstalls, Failure: s.pluginFailure, Marker: installs.Marker, Users: s.pluginUsers,
		SyncJobs: s.syncPluginJobs, ClaimKinds: s.claimKinds})
	s.installs = installs.NewManager(installs.Config{DB: c.DB, Client: installs.NewClient(c.GitHubURL, version),
		CacheDir: c.CacheDir, Version: version, Platform: platform(), Times: c.InstallTimes, Now: s.now,
		Found: s.plugins.Plugins, Changed: s.plugins.Changed})
	s.prices = &prices.Job{DB: c.DB, Now: s.now, Providers: s.marketDataProviders, Call: s.callInstallation}
	s.backup = &backup.Job{DB: c.DB, Version: version, Now: s.now, Enabled: s.enabledBackupDestinations}
	found, _ := s.plugins.Scan() // RunPlugins says why when it fails
	s.found.Store(&found)
	// Readers never see a nil snapshot. A server starts without a database (grodt routes and the route-table tests)
	// and with one that does not answer yet, which /health reports: RunPlugins refreshes the snapshot once the
	// database answers.
	if c.DB != nil {
		if err := s.plugins.Refresh(context.Background()); err != nil {
			slog.Warn("the plugins' snapshot cannot be read", "err", err)
		}
	}
	s.jobs = jobs.New(c.DB, instance, s.coreJobs(c.TestJobs))
	s.jobs.Now = s.now
	s.jobs.Owners = s.plugins.PluginOwners
	s.jobs.Running = s.host.Running
	if c.TestJobs != "" {
		s.jobs.Tick, s.jobs.Poll = time.Second, time.Second
	}
	for _, o := range c.Origins {
		if err := s.origins.AddTrustedOrigin(o); err != nil {
			return nil, err
		}
		u, _ := url.Parse(o) // AddTrustedOrigin refused a bad one
		s.hosts = append(s.hosts, strings.ToLower(u.Hostname()))
	}

	// The failing health check keeps its own body rather than the error shape: monitors read "status" either way,
	// and the error codes of api.md have none for an unreachable database.
	s.handle("GET /api/v1/health", Anyone, func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		failed, err := s.jobs.Failed(ctx)
		var unavailable int
		if err == nil {
			unavailable, err = s.plugins.UnavailablePlugins(ctx)
		}
		if err != nil {
			slog.Error("health: the database is unreachable", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, api.Health{Status: "database unreachable"})
			return nil
		}
		writeJSON(w, http.StatusOK, api.Health{Status: "ok", FailedJobs: failed, UnavailablePlugins: unavailable})
		return nil
	})
	s.handle("GET /api/v1/meta", Anyone, func(w http.ResponseWriter, r *http.Request) error {
		writeJSON(w, http.StatusOK, api.Meta{
			ServerVersion:       version,
			APIVersions:         []string{"v1"},
			OldestClientVersion: oldestClientVersion,
		})
		return nil
	})
	s.handle("GET /api/v1/server/update", User, s.getServerUpdate)
	s.handle("POST /api/v1/server/update/check", User, s.postServerUpdateCheck)
	s.handle("POST /api/v1/server/update", User, s.postServerUpdate)
	s.handle("GET /api/v1/setup", Anyone, s.getSetup)
	s.handle("POST /api/v1/setup", Anyone, s.postSetup)
	s.handle("POST /api/v1/session", Anyone, s.postSession)
	s.handle("DELETE /api/v1/session", User, s.deleteSession)
	s.handle("GET /api/v1/me", User, s.getMe)
	s.handle("PATCH /api/v1/me", User, s.patchMe)
	s.handle("POST /api/v1/me/password", User, s.postPassword)
	s.handle("GET /api/v1/brokerages", User, s.getBrokerages)
	s.handle("POST /api/v1/brokerages", User, s.postBrokerage)
	s.handle("GET /api/v1/brokerages/{id}", User, s.getBrokerage)
	s.handle("PATCH /api/v1/brokerages/{id}", User, s.patchBrokerage)
	s.handle("DELETE /api/v1/brokerages/{id}", User, s.deleteBrokerage)
	s.handle("GET /api/v1/accounts", User, s.getAccounts)
	s.handle("POST /api/v1/accounts", User, s.postAccount)
	s.handle("GET /api/v1/accounts/{id}", User, s.getAccount)
	s.handle("PATCH /api/v1/accounts/{id}", User, s.patchAccount)
	s.handle("DELETE /api/v1/accounts/{id}", User, s.deleteAccount)
	s.handle("GET /api/v1/portfolios", User, s.getPortfolios)
	s.handle("POST /api/v1/portfolios", User, s.postPortfolio)
	s.handle("PUT /api/v1/portfolios/order", User, s.putPortfolioOrder)
	s.handle("GET /api/v1/portfolios/{id}", User, s.getPortfolio)
	s.handle("PATCH /api/v1/portfolios/{id}", User, s.patchPortfolio)
	s.handle("DELETE /api/v1/portfolios/{id}", User, s.deletePortfolio)
	s.handle("GET /api/v1/plan-lines", User, s.getPlanLines)
	s.handle("POST /api/v1/plan-lines", User, s.postPlanLine)
	s.handle("PUT /api/v1/plan-lines/order", User, s.putPlanLineOrder)
	s.handle("PATCH /api/v1/plan-lines/{id}", User, s.patchPlanLine)
	s.handle("DELETE /api/v1/plan-lines/{id}", User, s.deletePlanLine)
	s.handle("GET /api/v1/transactions", User, s.getTransactions)
	s.handle("POST /api/v1/transactions", User, s.postTransaction)
	s.handle("GET /api/v1/transactions/{id}", User, s.getTransaction)
	s.handle("PATCH /api/v1/transactions/{id}", User, s.patchTransaction)
	s.handle("DELETE /api/v1/transactions/{id}", User, s.deleteTransaction)
	s.handle("POST /api/v1/transfers", User, s.postTransfer)
	s.handle("POST /api/v1/transactions/batch", User, s.postTransactionBatch)
	s.handle("POST /api/v1/imports/preview", User, s.postImportPreview)
	s.handle("POST /api/v1/imports", User, s.postImport)
	s.handle("GET /api/v1/cash", User, s.getCash)
	s.handle("GET /api/v1/holdings", User, s.getHoldings)
	s.handle("GET /api/v1/holdings/{instrumentId}", User, s.getHolding)
	s.handle("GET /api/v1/instruments", User, s.getInstruments)
	s.handle("POST /api/v1/instruments", User, s.postInstrument)
	s.handle("GET /api/v1/instruments/search", User, s.searchInstruments)
	s.handle("GET /api/v1/instruments/{id}", User, s.getInstrument)
	s.handle("PATCH /api/v1/instruments/{id}", User, s.patchInstrument)
	s.handle("DELETE /api/v1/instruments/{id}", User, s.deleteInstrument)
	s.handle("PUT /api/v1/instruments/{id}/hidden", User, s.putInstrumentHidden)
	s.handle("DELETE /api/v1/instruments/{id}/hidden", User, s.deleteInstrumentHidden)
	s.handle("GET /api/v1/instruments/{id}/quotes", User, s.getQuotes)
	s.handle("POST /api/v1/instruments/{id}/splits", User, s.postInstrumentSplit)
	s.handle("PUT /api/v1/splits/{id}", User, s.putSplit)
	s.handle("DELETE /api/v1/splits/{id}", User, s.deleteSplit)
	s.handle("POST /api/v1/splits/{id}/fix", User, s.postSplitFix)
	s.handle("POST /api/v1/splits/{id}/keep", User, s.postSplitKeep)
	s.handle("GET /api/v1/provider-codes", User, s.getProviderCodes)
	s.handle("PUT /api/v1/provider-codes", User, s.putProviderCode)
	s.handle("GET /api/v1/plugins", User, s.getPlugins)
	s.handle("POST /api/v1/plugins/{id}/enable", User, s.postPluginEnable)
	s.handle("POST /api/v1/plugins/{id}/disable", User, s.postPluginDisable)
	s.handle("POST /api/v1/plugins/{id}/routes/{route}", User, s.postPluginRoute)
	s.handle("POST /api/v1/plugins/{id}/views/{view}", User, s.postPluginView)
	s.handle("POST /api/v1/plugins/{id}/actions/{action}", User, s.postPluginAction)
	s.handle("GET /api/v1/ui", User, s.getPluginUI)
	s.handle("GET /api/v1/plugins/{id}/settings", User, s.getPluginSettings)
	s.handle("PUT /api/v1/plugins/{id}/settings", User, s.putPluginSettings)
	s.handle("GET /api/v1/plugins/{id}/my-settings", User, s.getPluginUserSettings)
	s.handle("PUT /api/v1/plugins/{id}/my-settings", User, s.putPluginUserSettings)
	s.handle("GET /api/v1/plugin-directory", User, s.getPluginDirectory)
	s.handle("POST /api/v1/plugin-installs/releases", User, s.postPluginInstallsReleases)
	s.handle("POST /api/v1/plugin-installs/preview", User, s.postPluginPreview)
	s.handle("POST /api/v1/plugin-installs", User, s.postPluginInstall)
	s.handle("POST /api/v1/plugin-installs/{id}/releases", User, s.postPluginInstallReleases)
	s.handle("POST /api/v1/plugin-installs/{id}/preview", User, s.postPluginInstallPreview)
	s.handle("POST /api/v1/plugin-installs/{id}/update", User, s.postPluginInstallUpdate)
	s.handle("PUT /api/v1/plugin-installs/{id}/token", User, s.putPluginInstallToken)
	s.handle("GET /api/v1/plugin-installs/{id}/data", User, s.getPluginInstallData)
	s.handle("DELETE /api/v1/plugin-installs/{id}", User, s.deletePluginInstall)
	s.handle("GET /api/v1/market-data-providers", User, s.getMarketDataProviders)
	s.handle("PUT /api/v1/market-data-providers/order", User, s.putMarketDataProviderOrder)
	s.handle("GET /api/v1/jobs", User, s.getJobs)
	s.handle("GET /api/v1/jobs/{id}/runs", User, s.getJobRuns)
	s.handle("POST /api/v1/jobs/{id}/run", User, s.postJobRun)
	s.handle("GET /api/v1/data-status", User, s.getDataStatus)
	s.handle("POST /api/v1/backup/run", User, s.postBackupRun)
	s.handle("POST /api/v1/backup/download", User, s.postBackupDownload)
	s.handle("PUT /api/v1/backup/settings", User, s.putBackupSettings)
	s.handle("POST /api/v1/backup/locations", User, s.postBackupLocation)
	s.handle("PUT /api/v1/backup/locations/{id}", User, s.putBackupLocation)
	s.handle("DELETE /api/v1/backup/locations/{id}", User, s.deleteBackupLocation)
	s.handle("POST /api/v1/backup/passphrase", User, s.postBackupPassphrase)
	s.handle("POST /api/v1/backup/passphrase/confirm", User, s.postBackupPassphraseConfirm)
	s.handle("POST /api/v1/backup/passphrase/reveal", User, s.postBackupPassphraseReveal)
	s.handle("POST /api/v1/backup/locations/{id}/test", User, s.postBackupTest)
	s.handle("GET /api/v1/screens/backups", User, s.getBackupsScreen)
	s.handle("GET /api/v1/screens/home", User, s.getHomeScreen)
	s.handle("GET /api/v1/screens/wealth", User, s.getWealthScreen)
	s.handle("GET /api/v1/screens/holdings", User, s.getHoldingListScreen)
	s.handle("GET /api/v1/screens/account/{id}", User, s.getAccountScreen)
	s.handle("GET /api/v1/screens/portfolio/{id}", User, s.getPortfolioScreen)
	s.handle("GET /api/v1/screens/brokerage/{id}", User, s.getBrokerageScreen)
	s.handle("GET /api/v1/screens/holding/{instrumentId}", User, s.getHoldingScreen)
	s.handle("GET /api/v1/screens/transactions", User, s.getTransactionsScreen)
	s.handle("GET /api/v1/screens/transaction/{id}", User, s.getTransactionScreen)
	s.handle("GET /api/v1/screens/jobs", User, s.getJobsScreen)
	// Every method, so that an unknown address or method under /api answers in the error shape.
	s.handle("/api/", Anyone, func(w http.ResponseWriter, r *http.Request) error { return errNotFound })
	// Every method too: "GET /" would conflict with "/api/" in ServeMux. A path with a file extension is a file and
	// may answer 404; any other path is an address of the web app, which routes it itself.
	files := http.FileServerFS(c.WebApp)
	s.handle("/", Anyone, func(w http.ResponseWriter, r *http.Request) error {
		if path.Ext(r.URL.Path) != "" {
			// Vite names every file under /assets/ by its content: a new build has new names, so they are cached for
			// good; any other file, index.html first, is revalidated.
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, r)
			return nil
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, c.WebApp, "index.html")
		return nil
	})
	return s, nil
}

// platform is this server's platform, as a plugin's binary is named in a release's archive.
func platform() string { return runtime.GOOS + "-" + runtime.GOARCH }

// callInstallation calls the handler of the plugin id for the whole installation, with no owner: what the prices job
// and the market-data search do.
func (s *Server) callInstallation(ctx context.Context, plugin, handler string, body []byte) ([]byte, error) {
	return s.host.Call(ctx, plugin, nil, handler, body)
}

// typed answers an SDK call with f, which takes the call's JSON body decoded into T.
func typed[T any](f func(ctx context.Context, c plugins.Caller, req T) (any, error)) plugins.Method {
	return func(ctx context.Context, c plugins.Caller, body []byte) (any, error) {
		var req T
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		return f(ctx, c, req)
	}
}

// ownerOnly refuses an SDK call that is for the whole installation, which has no ledger, and otherwise answers it
// with f.
func ownerOnly(f plugins.Method) plugins.Method {
	return func(ctx context.Context, c plugins.Caller, body []byte) (any, error) {
		if c.Owner == nil {
			return nil, errors.New("ledger: this call is for the whole installation, not for an owner, so it has no ledger")
		}
		return f(ctx, c, body)
	}
}

// Routes returns every route in the order it was registered.
func (s *Server) Routes() []Route { return s.routes }

// handle registers h for pattern, callable by access. Every route goes through here.
func (s *Server) handle(pattern string, access Access, handler handlerFunc) {
	s.routes = append(s.routes, Route{Pattern: pattern, Access: access})
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		switch access {
		case Anyone:
			if err := handler(w, r); err != nil {
				writeErr(w, err)
			}
		case User:
			u, err := s.authenticate(w, r)
			if err != nil {
				writeErr(w, err)
				return
			}
			if err := handler(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u))); err != nil {
				writeErr(w, err)
			}
		default:
			slog.Error("a route declares no access level", "pattern", pattern)
			writeErr(w, newError(http.StatusForbidden, "forbidden", "This route does not say who may call it.", nil))
		}
	})
}

// contentSecurityPolicy allows scripts and styles only from Grodt itself, and images and fonts also data:, as Vite
// inlines small files.
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; font-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// ServeHTTP sets the security headers, refuses a request for a name this server does not answer to, refuses a
// state-changing request from a foreign origin or without a JSON content type, then routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	if host := hostName(r.Host); !s.knownHost(r) {
		writeErr(w, newError(http.StatusMisdirectedRequest, "unknown_host", "This server does not answer to the name "+host+": add its address to ORIGINS, such as https://"+host+".", nil))
		return
	}
	if err := s.origins.Check(r); err != nil {
		writeErr(w, newError(http.StatusForbidden, "bad_origin", "This request came from a page the server does not trust.", nil))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeErr(w, newError(http.StatusBadRequest, "bad_request", "The request needs Content-Type: application/json.", nil))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

// hostName is the hostname of a host:port, without its port and its IPv6 brackets.
func hostName(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
}

// knownHost says whether the request's Host names this server: the request came straight from a trusted proxy, or the
// hostname is an IP address, has no dot, ends with .local or .localhost, or is one of the origins besides the server's
// own. Any other name could be a DNS rebinding attempt, and is refused.
func (s *Server) knownHost(r *http.Request) bool {
	if s.trusted(peer(r)) {
		return true
	}
	host := strings.ToLower(hostName(r.Host))
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") ||
		slices.Contains(s.hosts, host)
}

// writeInternal logs err and writes an internal error, which says nothing about err to the client.
func writeInternal(w http.ResponseWriter, err error) {
	slog.Error("a request failed", "err", err)
	writeErr(w, newError(http.StatusInternalServerError, "internal", "Something went wrong on the server.", nil))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("writing a response failed", "err", err)
	}
}
