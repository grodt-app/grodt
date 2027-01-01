package acceptance

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// This is the only file of the suite that uses the database or the core's packages besides the API: nothing here is
// behaviour, it is the state a test cannot see over HTTP. A test asks these helpers for it, so that a change to how
// the core stores what it stores breaks one file.

// openData opens the database in a data folder for a test that reads or changes it itself, and closes it when the
// test ends. Against the image the database belongs to the image's user, so the test is skipped there.
func openData(t testing.TB, dir string) *db.DB {
	t.Helper()
	if os.Getenv("GRODT_IMAGE") != "" {
		t.Skip("opens the database, which belongs to the image's user")
	}
	ctx := context.Background()
	d, err := db.Open(ctx, dir)
	if err != nil {
		t.Fatalf("opening the database in %s: %v", dir, err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Errorf("closing the database in %s: %v", dir, err)
		}
	})
	return d
}

// transientTables hold only transient state and are in no backup.
var transientTables = []string{"sessions", "limit_counters", "setup_code", "job_runs"}

// digests reads every table of the database in dir but the transient ones as "<rows> <hex sha256 of its rows>", each
// row as the text of its values with the rows sorted, and schema_migrations as the names of the migrations applied, so
// that two databases compare table by table.
func digests(t *testing.T, dir string) map[string]string { return digestsOf(t, dir, false) }

// digestsOf is digests; with skipSecrets it leaves out the rows of the settings tables that are secrets, which a
// backup without a passphrase does not hold.
func digestsOf(t *testing.T, dir string, skipSecrets bool) map[string]string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "grodt.db")); errors.Is(err, os.ErrNotExist) {
		return map[string]string{} // a folder with no database has no tables
	} else if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	d := openData(t, dir)
	rows, err := d.Query(ctx, "SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, table := range tables {
		if slices.Contains(transientTables, table) {
			continue
		}
		if table == "schema_migrations" { // when each was applied differs; which were does not
			rows, err := d.Query(ctx, "SELECT name FROM schema_migrations ORDER BY name")
			if err != nil {
				t.Fatal(err)
			}
			names, err := db.CollectRows(rows, db.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			all[table] = fmt.Sprintf("%d %s", len(names), strings.Join(names, "\n"))
			continue
		}
		rows, err := d.Query(ctx, "SELECT name FROM pragma_table_xinfo($1) WHERE hidden != 1 ORDER BY cid", table)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := db.CollectRows(rows, db.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if table == "backup_settings" {
			// That a restore brought back no passphrase is the restore's note about the file, not content the backup
			// holds: the tests that read it read it on the Backups screen.
			columns = slices.DeleteFunc(columns, func(name string) bool { return name == "restored_unencrypted" })
		}
		if skipSecrets && table == "backup_location_settings" {
			continue // a backup without a passphrase holds no location setting
		}
		quoted := make([]string, len(columns))
		for i, name := range columns {
			quoted[i] = `"` + name + `"`
		}
		query := "SELECT " + strings.Join(quoted, ", ") + " FROM " + table
		if skipSecrets && (table == "plugin_settings" || table == "plugin_user_settings") {
			query += " WHERE secret = 0"
		}
		rows, err = d.Query(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		var texts []string
		for rows.Next() {
			values := make([]any, len(columns))
			ptrs := make([]any, len(columns))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			texts = append(texts, fmt.Sprint(values...))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(texts)
		sum := sha256.Sum256([]byte(strings.Join(texts, "\n")))
		all[table] = fmt.Sprintf("%d %x", len(texts), sum)
	}
	return all
}

// rowCount is the number of rows a digest counts.
func rowCount(digest string) int {
	var n int
	fmt.Sscan(digest, &n)
	return n
}

// fillEveryKind fills a new database with every kind of data through the API: two users, accounts, a portfolio,
// transactions of every type, an equity with its quotes, exchange rates, an instrument override, the provider order, a
// split and its kept answer, a plugin's settings with a secret and a provider limit, its owner and shared documents with
// awkward text, a kind of its own, a batch, a row the owner deleted and an imported CSV with its saved mapping. It
// returns the server, Adam (the first user) and the probe's folder.
// Whether a fresh server backs up at start is a race with the first user's zone, which moves the schedule's start
// (schedule_since) to then, so it waits only until no backup is running or about to run.
func fillEveryKind(t *testing.T) (*server, *client, string) {
	t.Helper()
	apitest.WithTestJobs(t, envSetter(t))
	// The real clock: the backup run's file is named by the second it ran in, and two runs must not share one.
	apitest.WithFakeRates(t, "", time.Now().UTC().Format(time.DateOnly), envSetter(t))
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "market")
	probe := installProbe(t, dir, "probe")
	// An install from GitHub too, so that plugin_installs has a row: a probe of its own id, as the folder's is probe.
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-cache", "v1.0.0", false,
		asset{"probe-cache-v1.0.0.tar.gz", probeArchiveAs(t, "probe-cache", "1.0.0")})
	editManifest(t, probe, func(m map[string]any) {
		m["settings"] = map[string]any{
			"apiKey": map[string]any{"label": "API key", "secret": true, "required": true},
			"region": map[string]any{"label": "Region"},
			"zone":   map[string]any{"label": "Zone", "perUser": true},
		}
		m["providers"] = map[string]any{"example-api": map[string]any{"perDay": 2}}
		m["collections"] = map[string]any{"purchases": purchases, "catalog": catalog}
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}}
		m["instrumentKinds"] = probeBond
	})
	srv, adam := start(t, zone("Europe/Budapest"))
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := newClientAs(t, srv, "Eve", "eve-password-for-tests")

	enable(t, adam, "market")
	waitForPlugin(t, adam, "market", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	adam.Want("PUT", "/api/v1/market-data-providers/order", api.ProviderOrder{IDs: []string{"market.second", "market.first"}}, http.StatusOK)
	enable(t, adam, "probe")
	enable(t, eve, "probe")
	preview := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-cache", Tag: "v1.0.0"}, http.StatusOK)
	adam.Want("POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-cache",
		Tag: "v1.0.0", SHA256: preview.SHA256, Password: apitest.Password}, http.StatusCreated)
	putSettings(t, adam, map[string]any{"settings": map[string]string{"apiKey": fakeKey, "region": "eu"},
		"limits": map[string]any{"example-api": map[string]any{"perDay": 3}}})
	putMySettings(t, eve, map[string]any{"settings": map[string]string{"zone": "eu"}})
	waitForPlugin(t, adam, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })

	broker := apitest.AddBrokerage(t, adam, "Broker")
	euros, dollars := apitest.AddAccount(t, adam, broker, "Euros", "EUR"), apitest.AddAccount(t, adam, broker, "Dollars", "USD")
	growth := apitest.AddPortfolio(t, adam, "Growth", "EUR")
	apitest.PostTransaction(t, adam, apitest.Entry("deposit", euros, &growth, "2026-11-02", "10000.12", "EUR", ""))
	apitest.PostTransaction(t, adam, apitest.Entry("deposit", dollars, nil, "2026-11-02", "500", "USD", ""))
	apitest.PostTransaction(t, adam, apitest.Entry("withdrawal", euros, &growth, "2026-11-03", "100.5", "EUR", ""))
	apitest.PostTransaction(t, adam, apitest.Entry("fee", euros, &growth, "2026-11-03", "1.99", "EUR", ""))
	asml := addEquity(t, adam, "ASML", "XAMS", "EUR", "ASML Holding").ID.String()
	apitest.AddPlanLine(t, adam, new(growth.ID.String()), "144.50", "EUR", "monthly")
	apitest.PostTransaction(t, adam, apitest.Trade("buy", euros, &growth, "2026-11-04", asml, "3.5", "650.12345678", "cash"))
	apitest.PostTransaction(t, adam, apitest.Trade("sell", euros, &growth, "2026-11-05", asml, "1", "655", "cash"))
	apitest.PostTransaction(t, adam, apitest.With(apitest.Entry("income", euros, &growth, "2026-11-06", "4.2", "EUR", "cash"), map[string]any{"instrumentId": asml}))
	apitest.Transfer(t, adam, apitest.TransferBody(apitest.Place(euros, &growth), apitest.Place(euros, nil), "2026-11-09", "50", "EUR"))
	adam.Want("PATCH", "/api/v1/instruments/"+asml, map[string]any{"name": "ASML", "stockShare": "0.95"}, http.StatusOK)
	vwce := addEquity(t, adam, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World")
	adam.Want("PUT", "/api/v1/instruments/"+vwce.ID.String()+"/hidden", nil, http.StatusNoContent)
	code := api.ProviderCodeSet{InstrumentID: asml, ProviderID: "market.first", Code: "ASML.XAMS@first"}
	adam.Want("PUT", "/api/v1/provider-codes", code, http.StatusOK)
	split := apitest.Must[api.Split](adam, "POST", "/api/v1/instruments/"+asml+"/splits",
		api.SplitWrite{Date: "2026-11-12", NewUnits: 2, OldUnits: 1}, http.StatusCreated)
	adam.Want("POST", "/api/v1/splits/"+split.ID.String()+"/keep", nil, http.StatusNoContent)

	putDocument(t, adam, "probe", "purchases", "first", `{"series": "A", "amount": "1.234567890123456789", "settled": "2026-11-03"}`)
	putDocument(t, adam, "probe", "purchases", "awkward", `{"series": "tab\there, line\nbreak, back\\slash, \\N, 'quotes', ünïcødé ✓", "amount": "1", "settled": "2026-11-03"}`)
	putDocument(t, eve, "probe", "purchases", "first", `{"series": "B", "amount": "2", "settled": "2026-11-04"}`)
	mustStorageJob(t, adam, probe, "probe.refresh", put("catalog", "PB2030", `{"series": "PB2030", "rate": "0.0525", "maturity": "2030-01-01"}`))
	kindInstrument(t, adam, "probe", "probe-bond", "PB2030", "HUF", "Probe bond 2030")
	bonds := apitest.AddAccount(t, adam, broker, "Bonds", "HUF")
	a := mustCommit(t, adam, "probe", false,
		createOp("coupon/1", apitest.Entry("deposit", bonds, nil, "2026-11-10", "1000", "HUF", "")),
		createOp("coupon/2", apitest.Entry("deposit", bonds, nil, "2026-11-11", "2000", "HUF", "")),
		putOp("purchases", "second", `{"series": "C", "amount": "3", "settled": "2026-11-05"}`))
	adam.Want("DELETE", "/api/v1/transactions/"+a.Results[1].Transaction.ID, nil, http.StatusNoContent)
	// A key of a batch's update, for plugin_batch_operations: a document write has none.
	mustCommit(t, adam, "probe", false, updateOp("update/1", a.Results[0].Transaction.ID,
		apitest.Entry("deposit", bonds, nil, "2026-11-10", "1001", "HUF", "")))

	apitest.SetTimeZone(t, eve, "Europe/Paris")
	eveBroker := apitest.AddBrokerage(t, eve, "Bank")
	forint := apitest.AddAccount(t, eve, eveBroker, "Forint", "HUF")
	apitest.PostTransaction(t, eve, apitest.Entry("deposit", forint, nil, "2026-11-02", "123456", "HUF", ""))
	apitest.Import(t, eve, forint.ID.String(), "Date,Type,Amount\n2026-11-13,Deposit,42\n")

	for _, job := range []string{"fx", "prices", "housekeeping", "batch-keys", "plugin-updates"} {
		apitest.WaitIdle(t, adam, job)
	}
	waitForStartBackup(t, adam, "Europe/Budapest")
	return srv, adam, probe
}

// waitForStartBackup waits until the backup job runs in the first user's time zone zone and has no run active or about
// to start: a fresh install catches up its missed backup at start, and a zone change moves its schedule (see
// "Waiting on jobs" in README.md).
func waitForStartBackup(t *testing.T, c *client, zone string) {
	t.Helper()
	var backup api.Job
	apitest.Eventually(t, 15*time.Second, "the backup job's schedule to be in the first user's time zone", func() (bool, string) {
		backup = apitest.ListJobs(t, c)["backup"]
		return backup.TimeZone == zone, fmt.Sprintf("%+v", backup)
	})
	// Two of the test scheduler's one-second ticks, so that a pass that read the schedule before the zone's sync has
	// inserted its catch-up run, if any.
	time.Sleep(2 * time.Second)
	apitest.Eventually(t, 15*time.Second, "the backup job to have no active run", func() (bool, string) {
		backup = apitest.ListJobs(t, c)["backup"]
		return backup.Active == nil, fmt.Sprintf("%+v", backup)
	})
}

// makeBackup writes a backup of the database in dir to path with the core's own code, readable by everyone, and
// returns its manifest.
func makeBackup(t testing.TB, dir, path string) backup.Manifest {
	t.Helper()
	ctx := context.Background()
	d := openData(t, dir)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := backup.Make(ctx, d, "test", t.TempDir(), f, time.Now())
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatalf("making the backup %s: %v", path, err)
	}
	return m
}

// appliedMigrations returns the names of the migrations applied to the database in dir, in order.
func appliedMigrations(t *testing.T, dir string) []string {
	t.Helper()
	ctx := context.Background()
	rows, err := openData(t, dir).Query(ctx, "SELECT name FROM schema_migrations ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	names, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// anOlderDatabaseWithAdam makes a data folder migrated only up to migration that holds Adam, with the password hash a
// user of this Grodt gets, and the brokerage "Old broker".
func anOlderDatabaseWithAdam(t *testing.T, migration string) string {
	t.Helper()
	ctx := context.Background()
	hashes := dbtest.New(t)
	createUser(t, hashes, "Adam", apitest.Password)
	var hash string
	if err := openData(t, hashes).QueryRow(ctx, "SELECT password_hash FROM users").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	old := dbtest.NewAt(t, migration)
	oldConn := openData(t, old)
	if _, err := oldConn.Exec(ctx, `INSERT INTO users (id, username, password_hash, time_zone)
		VALUES ('01a20000-0000-7000-8000-000000000001', 'Adam', $1, 'Europe/Budapest')`, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := oldConn.Exec(ctx, `INSERT INTO brokerages (id, owner_id, name, name_key)
		VALUES ('01a20000-0000-7000-8000-000000000002', '01a20000-0000-7000-8000-000000000001', 'Old broker', 'old broker')`); err != nil {
		t.Fatal(err)
	}
	return old
}

// databaseWithTable makes a SQLite database in dir that is not Grodt's, with a table mine.
func databaseWithTable(t *testing.T, dir string) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(ctx, "CREATE TABLE mine (x TEXT)"); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

// addFutureMigration records in the database in dir a migration this Grodt does not have.
func addFutureMigration(t *testing.T, dir, name string) {
	t.Helper()
	if _, err := openData(t, dir).Exec(context.Background(), "INSERT INTO schema_migrations (name) VALUES ($1)", name); err != nil {
		t.Fatal(err)
	}
}

// openSealed opens the sealed backup at path with age itself and an scrypt identity for passphrase, and returns the
// version of the Grodt that made it and its migrations. Against the image the file is its user's, mode 0600, which only
// the image reads: it is not opened.
func openSealed(t *testing.T, path, passphrase string) (string, []string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("age-encryption.org/v1\n")) {
		t.Fatalf("%s starts with %q, want age's header", filepath.Base(path), b[:min(len(b), 22)])
	}
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(b), id)
	if err != nil {
		t.Fatalf("age cannot open %s with the passphrase: %v", filepath.Base(path), err)
	}
	gz, err := gzip.NewReader(r)
	if err != nil {
		t.Fatalf("opened with age, %s is no gzip: %v", filepath.Base(path), err)
	}
	dir := t.TempDir()
	f, err := os.OpenFile(filepath.Join(dir, "grodt.db"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(f, gz); err != nil {
		f.Close()
		t.Fatalf("reading %s to its end: %v", filepath.Base(path), err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	d := openData(t, dir)
	ctx := context.Background()
	var version string
	if err := d.QueryRow(ctx, "SELECT version FROM backup_info").Scan(&version); err != nil {
		t.Fatalf("opened with age, %s holds no backup_info: %v", filepath.Base(path), err)
	}
	rows, err := d.Query(ctx, "SELECT name FROM schema_migrations ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	migrations, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return version, migrations
}

// userID returns the id of the user username, read from the database of srv: no route tells a user their id.
func userID(t *testing.T, srv *server, username string) string {
	t.Helper()
	conn := openData(t, srv.DataDir)
	var id string
	if err := conn.QueryRow(context.Background(), "SELECT id FROM users WHERE username = $1", username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// ageKeys makes the batch keys named, or every one when none is named, last sent days ago, as if that much time had
// passed; and every row the owner deleted deleted a year ago, so that a prune by age would reach those too.
func ageKeys(t *testing.T, srv *server, c *client, days int, keys ...string) {
	t.Helper()
	startRunDone(t, c)
	ctx := context.Background()
	conn := openData(t, srv.DataDir)
	query := "UPDATE plugin_batch_operations SET used_at = $1"
	args := []any{time.Now().AddDate(0, 0, -days)}
	if len(keys) > 0 {
		marks := make([]string, len(keys))
		for i, key := range keys {
			marks[i] = fmt.Sprintf("$%d", i+2)
			args = append(args, key)
		}
		query += " WHERE key IN (" + strings.Join(marks, ", ") + ")"
	}
	tag, err := conn.Exec(ctx, query, args...)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) > 0 && tag.RowsAffected() != int64(len(keys)) {
		t.Fatalf("aged %d of the keys %v", tag.RowsAffected(), keys)
	}
	if _, err := conn.Exec(ctx, "UPDATE owner_deleted_rows SET deleted_at = $1", time.Now().AddDate(-1, 0, 0)); err != nil {
		t.Fatal(err)
	}
}

// passAMinute moves every limit counter of srv's database one window back, as if a minute had passed. Call it at most
// once per test, after inOneWindow, while the tests hold one window.
func passAMinute(t *testing.T, srv *server) {
	t.Helper()
	conn := openData(t, srv.DataDir)
	if _, err := conn.Exec(context.Background(), "UPDATE limit_counters SET window_start = $1", time.Now().Add(-time.Minute).Truncate(time.Minute)); err != nil {
		t.Fatal(err)
	}
}

// setQuotePrice makes the quote of instrument on date the one the database in dir holds, as if the prices job had
// stored price when it fetched it that day.
func setQuotePrice(t *testing.T, dir, instrument, date, price string) {
	t.Helper()
	if _, err := openData(t, dir).Exec(context.Background(), `UPDATE quotes SET price = $2, fetched_at = '2026-11-13T11:00:00.000000Z'
		WHERE instrument_id = $1 AND date = $3`, instrument, price, date); err != nil {
		t.Fatal(err)
	}
}

// sessionLastUsed returns when the session token was last used, read from the database in dir.
func sessionLastUsed(t *testing.T, dir, token string) time.Time {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	var used time.Time
	if err := openData(t, dir).QueryRow(context.Background(),
		"SELECT last_used_at FROM sessions WHERE token_hash = $1", hash[:]).Scan(&used); err != nil {
		t.Fatal(err)
	}
	return used
}
