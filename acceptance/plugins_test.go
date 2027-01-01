package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// listPlugins returns the items of GET /api/v1/plugins of the server c is logged in to.
func listPlugins(t *testing.T, c *client) []api.Plugin {
	t.Helper()
	return apitest.Must[api.List[api.Plugin]](c, "GET", "/api/v1/plugins", nil, http.StatusOK).Items
}

func TestThePluginFolderIsReadAndEveryManifestErrorIsListed(t *testing.T) {
	t.Parallel()
	dir, err := filepath.Abs("testdata/plugins")
	if err != nil {
		t.Fatal(err)
	}
	setEnv(t, "PLUGINS_DIR", dir)
	_, c := start(t)

	// .hidden (a dot folder), no-manifest and notes.txt (a file) are not plugins.
	got := listPlugins(t, c)
	want := []struct{ id, status, error string }{
		{"example", "disabled", ""},
		{"misnamed", "invalid", `id: must equal the name of the plugin's folder, "misnamed"`},
		{"unknown-key", "invalid", "hooks: is not a field"},
		{"wrong-api", "invalid", "apiVersion: must be 2, the plugin API this Grodt supports, not 3"},
	}
	if len(got) != len(want) {
		t.Fatalf("GET /api/v1/plugins = %+v, want %d plugins", got, len(want))
	}
	for i, w := range want {
		p := got[i]
		if p.ID != w.id || p.Status != w.status || (p.Error == nil) != (w.error == "") || (p.Error != nil && *p.Error != w.error) {
			t.Errorf("plugin %d = %+v (error %v), want %s %s %q", i, p, p.Error, w.id, w.status, w.error)
		}
		if w.status == "invalid" && (p.Name != nil || p.Version != nil || p.Description != nil) {
			t.Errorf("%s has a name, version or description from a manifest that is not valid", p.ID)
		}
	}
	if p := got[0]; p.Name == nil || *p.Name != "Example Finance" || p.Version == nil || *p.Version != "1.2.0" ||
		p.Description == nil || *p.Description != "Prices and ticker search from Example Finance." {
		t.Errorf("example = %+v, want its manifest's name, version and description", p)
	}
}

func TestWithoutPluginsDirNoFolderBesideTheBinaryIsRead(t *testing.T) {
	t.Parallel()
	inImage(t, "its binary is not a file here to copy")
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "plugins", "example"), os.DirFS("testdata/plugins/example")); err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(binary(t))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(filepath.Join(dir, "grodt"), os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	setEnv(t, "GRODT_BIN", filepath.Join(dir, "grodt"))
	setEnv(t, "PLUGINS_DIR", "")
	_, c := start(t)
	if got := listPlugins(t, c); len(got) != 0 {
		t.Fatalf("GET /api/v1/plugins = %+v, want none: without PLUGINS_DIR there is no plugin folder", got)
	}
}

var (
	probeOnce sync.Once
	probeDir  string // holds the probe binary; removed by TestMain
	probeErr  error
)

// probeSource is the folder probeBinary builds the probe in: named unlike the plugin, as a repository's checkout may be.
const probeSource = "grodt-probe"

// probeBinary builds the test plugin of testdata/probe with the build tool, once per run, from a copy outside this
// repository whose go.mod reaches this checkout's SDK (copyProbe), and returns its binary for this platform.
func probeBinary(t testing.TB) string {
	t.Helper()
	probeOnce.Do(func() {
		if probeDir, probeErr = os.MkdirTemp("", "grodt-probe-"); probeErr != nil {
			return
		}
		if probeErr = copyProbe(filepath.Join(probeDir, probeSource)); probeErr != nil {
			return
		}
		if out, err := buildPlugin(filepath.Join(probeDir, probeSource)); err != nil {
			probeErr = fmt.Errorf("building the probe plugin: %v\n%s", err, out)
		}
	})
	if probeErr != nil {
		t.Fatal(probeErr)
	}
	return filepath.Join(probeDir, probeSource, "bin", runtime.GOOS+"-"+runtime.GOARCH)
}

// copyProbe copies testdata/probe, a module of its own, to the folder dst, and points the replace in its go.mod at
// this checkout's SDK, as a plugin repository outside this one would until the SDK is tagged.
func copyProbe(dst string) error {
	if err := os.CopyFS(dst, os.DirFS(filepath.Join("testdata", "probe"))); err != nil {
		return err
	}
	sdk, err := filepath.Abs(filepath.Join("..", "sdk"))
	if err != nil {
		return err
	}
	cmd := exec.Command("go", "mod", "edit", "-replace", "github.com/grodt-app/grodt/sdk="+sdk)
	cmd.Dir = dst
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go mod edit: %v\n%s", err, out)
	}
	return nil
}

// buildPlugin runs `grodt-plugin build dir`, the build tool as this repository's go.mod pins it, and returns its output.
func buildPlugin(dir string) (string, error) {
	out, err := exec.Command("go", "tool", "grodt-plugin", "build", dir).CombinedOutput()
	return string(out), err
}

// installProbe makes the folder dir/<folder> a plugin: the manifest of testdata/<folder> (probe or prices) with the
// probe binary for this platform. It returns the plugin's folder.
func installProbe(t testing.TB, dir, folder string) string {
	t.Helper()
	plugin := filepath.Join(dir, folder)
	if err := os.CopyFS(plugin, os.DirFS(filepath.Join("testdata", folder))); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(probeBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(plugin, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugin, "bin", runtime.GOOS+"-"+runtime.GOARCH), b, 0o755); err != nil {
		t.Fatal(err)
	}
	clearRan(t, plugin)
	return plugin
}

// clearRan empties the file ran in the probe's folder, into which each probe process writes its pid when it starts.
// The folder is the tests', and only that file is writable for every user, so that the probe writes it in the image,
// which runs as its own user.
func clearRan(t testing.TB, folder string) {
	t.Helper()
	ran := filepath.Join(folder, "ran")
	if err := os.WriteFile(ran, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ran, 0o666); err != nil { // past the umask
		t.Fatal(err)
	}
}

// ranPID returns the pid of the probe process that last started in folder, or 0 if none has since clearRan.
func ranPID(t testing.TB, folder string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(folder, "ran"))
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(b))
	return pid
}

// pluginStatus returns the plugin id as c's user sees it in GET /api/v1/plugins.
func pluginStatus(t *testing.T, c *client, id string) api.Plugin {
	t.Helper()
	for _, p := range listPlugins(t, c) {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("GET /api/v1/plugins does not list %s", id)
	return api.Plugin{}
}

// enable enables the plugin id for c's user with the trust notice confirmed, and returns the answer.
func enable(t *testing.T, c *client, id string) api.Plugin {
	t.Helper()
	acknowledged := true
	return apitest.Must[api.Plugin](c, "POST", "/api/v1/plugins/"+id+"/enable", api.PluginEnable{Acknowledged: &acknowledged}, http.StatusOK)
}

// whoami is the answer of the probe's route whoami.
type whoami struct {
	Owner *string         `json:"owner"`
	PID   int             `json:"pid"`
	Sent  json.RawMessage `json:"sent"`
}

// callWhoami calls the route whoami of the plugin id as c's user, sending body, and fails unless it answers 200.
func callWhoami(t *testing.T, c *client, id string, body any) whoami {
	t.Helper()
	return route[whoami](t, c, id, "whoami", body)
}

// alive says whether the process pid still runs; a zombie, which only waits to be reaped, does not.
func alive(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return syscall.Kill(pid, 0) == nil // no /proc, as on macOS
	}
	f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
	return len(f) > 0 && f[0] != "Z"
}

// waitUntilGone waits up to 5 s for the process pid to end, and fails the test otherwise. The process is killed when
// the test ends either way, so that no test leaves one behind.
func waitUntilGone(t *testing.T, pid int, why string) {
	t.Helper()
	t.Cleanup(func() {
		if alive(pid) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	apitest.Eventually(t, 5*time.Second, fmt.Sprintf("the plugin process %d to end after %s", pid, why), func() (bool, string) {
		return !alive(pid), fmt.Sprintf("the process %d still runs", pid)
	})
}

func TestEnablingAPluginRunsItAndItsRouteCallsBackForTheUser(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	srv, c := start(t)

	if p := pluginStatus(t, c, "probe"); p.Status != "disabled" || p.Installation {
		t.Fatalf("probe before enabling = %+v, want disabled and not for the installation", p)
	}
	// Without the confirmation, the answer is the trust notice, and nothing runs.
	for _, body := range []any{nil, map[string]any{}, map[string]any{"acknowledged": false}} {
		status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/enable", body)
		if status != http.StatusPreconditionRequired || e.Code != "confirmation_required" || !strings.Contains(e.Message, "trusted code") {
			t.Errorf("enabling with %v = %d %+v, want 428 confirmation_required with the trust notice", body, status, e)
		}
	}
	time.Sleep(1500 * time.Millisecond) // more than one of the server's syncs
	if ranPID(t, folder) != 0 {
		t.Fatal("the plugin's code ran before it was enabled")
	}
	if p := pluginStatus(t, c, "probe"); p.Status != "disabled" {
		t.Fatalf("probe after enabling without confirmation = %+v, want disabled", p)
	}

	if p := enable(t, c, "probe"); p.Status != "running" || p.Error != nil {
		t.Fatalf("enabling probe answered %+v (error %v), want running", p, p.Error)
	}
	if ranPID(t, folder) == 0 {
		t.Fatal("the enabled plugin did not run")
	}
	// The core calls the plugin, which calls back for the user's id, and its answer is the response.
	w := callWhoami(t, c, "probe", map[string]any{"hello": "plugin"})
	if w.Owner == nil || *w.Owner != userID(t, srv, "Adam") || string(w.Sent) != `{"hello":"plugin"}` {
		t.Errorf("whoami = owner %v, sent %s; want Adam's id and the body sent", w.Owner, w.Sent)
	}
	if w := callWhoami(t, c, "probe", nil); string(w.Sent) != "null" {
		t.Errorf("whoami without a body was sent %s, want null", w.Sent)
	}
	c.WantError(t, "POST", "/api/v1/plugins/probe/routes/nothing", nil, http.StatusNotFound, "not_found", "")

	// A panic is recovered for that call only: the same process answers the next one.
	status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/routes/panic", nil)
	if status != http.StatusBadGateway || e.Code != "plugin_failed" || e.PluginID == nil || *e.PluginID != "probe" ||
		!strings.Contains(e.Message, "the probe panics on purpose") {
		t.Errorf("a panicking route = %d %+v, want 502 plugin_failed naming probe and the panic", status, e)
	}
	if after := callWhoami(t, c, "probe", nil); after.PID != w.PID {
		t.Errorf("after a panic the plugin runs as process %d, want the same %d", after.PID, w.PID)
	}

	// An SDK call from a goroutine that outlives its call is refused.
	c.Want("POST", "/api/v1/plugins/probe/routes/late", nil, http.StatusOK)
	var late string
	apitest.Eventually(t, 5*time.Second, "the late SDK call to finish", func() (bool, string) {
		c.Do("POST", "/api/v1/plugins/probe/routes/late-result", nil, &late)
		return late != "" && late != "pending", late
	})
	if late != "SDK call outside an active core call" {
		t.Errorf("an SDK call after its call ended got %q, want it refused", late)
	}

	// Disabling stops the process.
	p := apitest.Must[api.Plugin](c, "POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	apitest.Equal(t, "disabling probe", p.Status, "disabled")
	waitUntilGone(t, w.PID, "it was disabled")
	c.Want("POST", "/api/v1/plugins/probe/routes/whoami", nil, http.StatusNotFound)
}

// A plugin's answer over the cap fails that call only: the same process answers the next one.
func TestAPluginAnswerOverTheCapFailsTheCallOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	_, c := start(t)
	if p := enable(t, c, "probe"); p.Status != "running" {
		t.Fatalf("enabling probe answered %+v (error %v), want running", p, p.Error)
	}
	w := callWhoami(t, c, "probe", nil)
	status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/routes/huge", nil)
	if status != http.StatusBadGateway || e.Code != "plugin_failed" || e.PluginID == nil || *e.PluginID != "probe" {
		t.Errorf("an answer over the cap = %d %+v, want 502 plugin_failed naming probe", status, e)
	}
	if after := callWhoami(t, c, "probe", nil); after.PID != w.PID {
		t.Errorf("after an answer over the cap the plugin runs as process %d, want the same %d", after.PID, w.PID)
	}
}

func TestAPluginIsEnabledPerUserAndRunsWhileAnyoneHasItEnabled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, adam := start(t)
	eve := user(t, srv, "Eve")

	enable(t, adam, "probe")
	if p := pluginStatus(t, adam, "probe"); p.SDKVersion != nil {
		t.Errorf("probe, built with a replace for the SDK, is listed with sdkVersion %q, want null", *p.SDKVersion)
	}
	if p := pluginStatus(t, eve, "probe"); p.Status != "disabled" {
		t.Errorf("Eve sees probe, which only Adam enabled, as %+v; want disabled", p)
	}
	eve.WantError(t, "POST", "/api/v1/plugins/probe/routes/whoami", nil, http.StatusNotFound, "not_found", "")
	enable(t, eve, "probe")
	adamCall, eveCall := callWhoami(t, adam, "probe", nil), callWhoami(t, eve, "probe", nil)
	if eveCall.Owner == nil || *eveCall.Owner != userID(t, srv, "Eve") || adamCall.PID != eveCall.PID {
		t.Errorf("Eve's call = owner %v in process %d; want Eve's id, in Adam's process %d", eveCall.Owner, eveCall.PID, adamCall.PID)
	}
	adam.Want("POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	adam.Want("POST", "/api/v1/plugins/probe/routes/whoami", nil, http.StatusNotFound)
	apitest.Equal(t, "Eve's probe's process after Adam disabled his", callWhoami(t, eve, "probe", nil).PID, eveCall.PID)
	eve.Do("POST", "/api/v1/plugins/probe/disable", nil, nil)
	waitUntilGone(t, eveCall.PID, "the last user disabled it")
}

func TestAnInstallationPluginIsEnabledOnceByAUserForEveryone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "prices")
	srv, adam := start(t)
	eve := user(t, srv, "Eve")

	if p := pluginStatus(t, eve, "prices"); !p.Installation || p.Status != "disabled" {
		t.Fatalf("prices = %+v, want disabled and for the installation", p)
	}
	if p := enable(t, adam, "prices"); p.Status != "running" {
		t.Fatalf("Adam enabling prices answered %+v, want running", p)
	}
	if p := pluginStatus(t, eve, "prices"); p.Status != "running" {
		t.Errorf("Eve sees prices, which a user enabled, as %+v; want running", p)
	}
	// It serves the installation, so every user calls it, and its calls are for no owner.
	w := callWhoami(t, adam, "prices", nil)
	if w.Owner != nil {
		t.Errorf("a call of an installation plugin is for owner %s, want none", *w.Owner)
	}
	adam.Do("POST", "/api/v1/plugins/prices/disable", nil, nil)
	if p := pluginStatus(t, eve, "prices"); p.Status != "disabled" {
		t.Errorf("Eve sees prices as %+v after a user disabled it, want disabled", p)
	}
	waitUntilGone(t, w.PID, "a user disabled it")
}

func TestEnablingSurvivesARestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	first, a := start(t)
	enable(t, a, "probe")
	before := callWhoami(t, a, "probe", nil)

	// Stored: a server started later runs it at once, in a process of its own.
	first.stop()
	second := startServer(t, first.DataDir)
	c := newClientAs(t, second, "Adam", apitest.Password)
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	if after := callWhoami(t, c, "probe", nil); after.PID == before.PID {
		t.Errorf("after the restart the plugin runs as process %d, the one the first server ran", after.PID)
	}
}

// go-plugin leaves a plugin running when the core is killed; the SDK makes it exit. Against the image,
// the container is killed or stopped.
func TestKillingOrStoppingTheServerLeavesNoPluginProcess(t *testing.T) {
	t.Parallel()
	for how, end := range map[string]func(*server){"killed with SIGKILL": (*server).kill, "stopped with SIGTERM": (*server).stop} {
		dir := t.TempDir()
		setEnv(t, "PLUGINS_DIR", dir)
		installProbe(t, dir, "probe")
		srv, c := start(t)
		enable(t, c, "probe")
		w := callWhoami(t, c, "probe", nil)
		end(srv)
		waitUntilGone(t, w.PID, "the server was "+how)
	}
}

// go-plugin passes the core's whole environment to a plugin; the host passes only an allow-list.
func TestAPluginGetsOnlyTheAllowedEnvironment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	setEnv(t, "GRODT_TEST_SECRET", "must-not-reach-a-plugin")
	folder := installProbe(t, dir, "probe")
	srv, c := start(t) // with DATA_DIR
	enable(t, c, "probe")
	// check reads the environment the probe reports, refusing a variable off the allow-list: GRODT_PRIVATE_NETWORK
	// is on it for a manifest that asks for the server's own network, and for no other.
	check := func(allowPrivate bool) map[string]string {
		t.Helper()
		env := apitest.Must[[]string](c, "POST", "/api/v1/plugins/probe/routes/env", nil, http.StatusOK)
		got := map[string]string{}
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			got[k] = v
			// go-plugin's own: its handshake cookie and the PLUGIN_ variables of its protocol.
			allowed := slices.Contains([]string{"PATH", "TMPDIR", "HOME", "GRODT_PLUGIN_ID", "GRODT_PLUGIN_DIR"}, k) ||
				k == "GRODT_PRIVATE_NETWORK" && allowPrivate
			if !strings.HasPrefix(k, "PLUGIN_") && k != "GRODT_PLUGIN" && !allowed {
				t.Errorf("the plugin got %s, which is not on the allow-list", k)
			}
			if strings.Contains(v, srv.DataDir) || strings.Contains(v, "must-not-reach-a-plugin") {
				t.Errorf("the plugin got %s with the database address or the secret", k)
			}
		}
		if _, ok := got["DATA_DIR"]; ok {
			t.Error("the plugin got DATA_DIR")
		}
		if _, ok := got["DATABASE_URL"]; ok {
			t.Error("the plugin got DATABASE_URL")
		}
		if got["HOME"] != folder || got["GRODT_PLUGIN_DIR"] != folder || got["GRODT_PLUGIN_ID"] != "probe" || got["PATH"] != serverPATH(t) || got["TMPDIR"] == "" {
			t.Errorf("the plugin's environment is %v, want HOME and GRODT_PLUGIN_DIR %s, GRODT_PLUGIN_ID probe, the server's PATH and a TMPDIR", got, folder)
		}
		return got
	}
	if got := check(false); got["GRODT_PRIVATE_NETWORK"] != "" {
		t.Errorf("the plugin got GRODT_PRIVATE_NETWORK=%q, which it did not ask for", got["GRODT_PRIVATE_NETWORK"])
	}

	// A manifest that asks for the server's own network gets the variable; the update waits for its confirmation.
	old := callWhoami(t, c, "probe", nil)
	editManifest(t, folder, func(m map[string]any) { m["privateNetwork"] = true })
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "unconfirmed" })
	enable(t, c, "probe")
	waitForNewProcess(t, c, "probe", old.PID)
	if got := check(true); got["GRODT_PRIVATE_NETWORK"] != "1" {
		t.Errorf("the plugin asks for private networks but its environment has GRODT_PRIVATE_NETWORK=%q, want 1", got["GRODT_PRIVATE_NETWORK"])
	}
}

// serverPATH is the PATH the server runs with: the tests' own, or the image's.
func serverPATH(t *testing.T) string {
	image := os.Getenv("GRODT_IMAGE")
	if image == "" {
		return os.Getenv("PATH")
	}
	out, err := exec.Command("docker", "image", "inspect", "--format", `{{range .Config.Env}}{{println .}}{{end}}`, image).Output()
	if err != nil {
		t.Fatalf("reading the image's environment: %v", err)
	}
	for line := range strings.Lines(string(out)) {
		if path, ok := strings.CutPrefix(strings.TrimSpace(line), "PATH="); ok {
			return path
		}
	}
	return ""
}

func TestAPluginThatCannotStartOrIsNotValidIsSaidSo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	for _, folder := range []string{"example", "wrong-api"} { // example has no binary
		if err := os.CopyFS(filepath.Join(dir, folder), os.DirFS(filepath.Join("testdata", "plugins", folder))); err != nil {
			t.Fatal(err)
		}
	}
	_, c := start(t)

	p := enable(t, c, "example")
	want := "no binary for this platform: expected bin/" + runtime.GOOS + "-" + runtime.GOARCH + " in the plugin's folder"
	if p.Status != "failed" || p.Error == nil || *p.Error != want {
		t.Errorf("enabling example, which has no binary, answered %+v (error %v); want failed: %s", p, p.Error, want)
	}
	wantPluginError(t, c, "POST", "/api/v1/plugins/example/routes/whoami", nil, http.StatusServiceUnavailable, "plugin_unavailable", "example")
	acknowledged := true
	enabled := api.PluginEnable{Acknowledged: &acknowledged}
	c.WantError(t, "POST", "/api/v1/plugins/wrong-api/enable", enabled, http.StatusConflict, "conflict", "")
	c.WantError(t, "POST", "/api/v1/plugins/nowhere/enable", enabled, http.StatusNotFound, "not_found", "")
}
