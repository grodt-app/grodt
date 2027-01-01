package acceptance

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestBrowser runs each Playwright spec in web/browser against its own server on its own empty database and its own
// empty plugin folder. The spec gets the server's address in BASE_URL, its setup code in SETUP_CODE, its data folder
// in DATA_DIR, for a subcommand of the binary named by GRODT_BIN, its plugin folder in PLUGINS_DIR, and the test
// plugin's binary (testdata/probe) in PROBE_BIN. Each server has the test jobs too, with their folder, empty at the
// start, in GRODT_TEST_JOBS (see jobs_test.go), a folder writable by everyone for the probe's backup destination in
// PROBE_BACKUP_DIR (see backup_destinations_test.go), and fetches exchange rates from a fake that has published up to
// today, on the real clock that the specs post their transactions on (see fx_test.go). It asks a fake GitHub too,
// which has the releases v1.0.0 and v1.1.0 of grodt-app/plugin-probe, and its pre-release v1.1.0-rc.1 (see
// github_test.go).
func TestBrowser(t *testing.T) {
	t.Parallel()
	specs, err := filepath.Glob("../web/browser/*.spec.ts")
	if err != nil || len(specs) == 0 {
		t.Fatalf("no browser specs found in web/browser (err: %v)", err)
	}
	probe := probeBinary(t)
	// The fake every spec's server asks, made once for the run: the release to install, the newer one to update to,
	// and a pre-release to leave out unless a spec asks for it.
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"probe-v1.1.0.tar.gz", probeArchive(t, "1.1.0")})
	g.release("grodt-app/plugin-probe", "v1.1.0-rc.1", true,
		asset{"probe-v1.1.0-rc.1.tar.gz", probeArchive(t, "1.1.0-rc.1")})
	g.release("grodt-app/plugin-yahoo", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.list("grodt-app/plugin-probe", `{"id":"probe","name":"Probe","description":"A test plugin."}`)
	g.list("grodt-app/plugin-yahoo", `{"id":"yahoo","name":"Yahoo Finance","description":"Equity search and daily prices.","marketDataProviders":{"yahoo":{"name":"Yahoo Finance"}}}`)
	for _, spec := range specs {
		t.Run(filepath.Base(spec), func(t *testing.T) {
			pluginsDir := t.TempDir()
			setEnv(t, "PLUGINS_DIR", pluginsDir)
			jobsDir, _ := apitest.WithTestJobs(t, envSetter(t))
			probeBackupDir := backupFolder(t)
			setEnv(t, "PROBE_BACKUP_DIR", probeBackupDir)
			apitest.WithFakeRates(t, "", time.Now().UTC().Format(time.DateOnly), envSetter(t))
			s := startServer(t, dbtest.New(t))
			cmd := exec.Command("npx", "playwright", "test", filepath.Join("browser", filepath.Base(spec)))
			cmd.Dir = "../web"
			// The spec reads these three itself, as well as the server's address and the binary to run.
			cmd.Env = append(cmd.Environ(), "BASE_URL="+s.URL, "SETUP_CODE="+s.setupCode(), "DATA_DIR="+s.DataDir, "PROBE_BIN="+probe,
				"PLUGINS_DIR="+pluginsDir, "PROBE_BACKUP_DIR="+probeBackupDir, "GRODT_TEST_JOBS="+jobsDir)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("playwright failed: %v\n%s", err, out)
			}
		})
	}
}
