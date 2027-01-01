package acceptance

import (
	"debug/macho"
	endian "encoding/binary" // binary is the harness's grodt binary
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A panic in a goroutine of a plugin ends its process, which the core restarts with backoff.
func TestAPluginWhoseProcessCrashesIsRestartedWithBackoffWhileTheRestKeepsWorking(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	installProbe(t, dir, "prices")
	_, c := start(t)
	enable(t, c, "probe")
	enable(t, c, "prices")
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Bank"), "A", "EUR")
	before, other := callWhoami(t, c, "probe", nil), callWhoami(t, c, "prices", nil)

	// The second exit in a row waits longer.
	for _, wait := range []string{"500ms", "1s"} {
		c.Want("POST", "/api/v1/plugins/probe/routes/crash", nil, http.StatusOK)
		p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "restarting" })
		// While it restarts, a call to it is refused naming it, and the core and the other plugin keep answering.
		wantPluginError(t, c, "POST", "/api/v1/plugins/probe/routes/whoami", nil, http.StatusServiceUnavailable, "plugin_unavailable", "probe")
		apitest.PostTransaction(t, c, apitest.DepositBody(a, today, "1", "EUR"))
		apitest.Equal(t, "prices's process after probe crashed", callWhoami(t, c, "prices", nil).PID, other.PID)
		want := "its process exited (panic: the probe crashes on purpose); restarting in " + wait
		if p.Error == nil || *p.Error != want {
			t.Errorf("probe restarting has error %v, want %q", p.Error, want)
		}

		p = waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
		if want := "its process exited (panic: the probe crashes on purpose) and was restarted"; p.Error == nil || *p.Error != want {
			t.Errorf("probe running again has error %v, want %q", p.Error, want)
		}
		after := callWhoami(t, c, "probe", nil)
		if after.PID == before.PID {
			t.Errorf("probe runs as process %d after it crashed, want a new one", after.PID)
		}
		waitUntilGone(t, before.PID, "it crashed")
		before = after
	}
}

// writeOtherPlatform writes to path the header of a Mach-O executable for another platform than this one, which is
// all the core reads of it, and returns that platform.
func writeOtherPlatform(t *testing.T, path string) string {
	t.Helper()
	cpu, platform := macho.CpuAmd64, "darwin-amd64"
	if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" {
		cpu, platform = macho.CpuArm64, "darwin-arm64"
	}
	var h []byte
	for _, word := range []uint32{macho.Magic64, uint32(cpu), 0, uint32(macho.TypeExec), 0, 0, 0, 0} {
		h = endian.LittleEndian.AppendUint32(h, word)
	}
	if err := os.WriteFile(path, h, 0o755); err != nil {
		t.Fatal(err)
	}
	return platform
}

func TestABinaryThatCannotBeAPluginIsRefusedWithWhatToDoAndNotRestarted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	_, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Bank"), "A", "EUR")
	platform := runtime.GOOS + "-" + runtime.GOARCH
	bin := filepath.Join(dir, "probe", "bin", platform)
	write := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ask := ": ask the plugin's author for a " + platform + " build"

	for _, step := range []struct {
		name    string
		spoil   func() string // makes the installed probe a bad plugin, and returns the error it should get
		started bool          // whether its binary runs before it is refused
		fix     func()        // if not nil, makes it a good plugin again, which then starts by itself
		prefix  bool          // whether the error may say more after that: only Grodt's own words are checked
	}{
		{"a binary for another platform", func() string {
			return "bin/" + platform + " is built for " + writeOtherPlatform(t, bin) + ask
		}, false, nil, false},
		{"a script, which the core does not run", func() string {
			write(bin, "#!/bin/sh\ntouch ran\n")
			return "bin/" + platform + " is not a " + platform + " executable" + ask
		}, false, nil, false},
		{"a binary its user may not read and run, as one unpacked without its modes", func() string {
			if err := os.Chmod(bin, 0o600); err != nil {
				t.Fatal(err)
			}
			return "bin/" + platform + " cannot be read and run by the user Grodt runs as: make it readable and executable for everyone (chmod 755)"
		}, false, func() {
			if err := os.Chmod(bin, 0o755); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"a binary that prints something else than the handshake", func() string {
			write(filepath.Join(dir, "probe", "misbehave"), "garbage")
			return "the plugin failed the handshake"
		}, true, nil, true},
		{"a binary for another plugin API", func() string {
			write(filepath.Join(dir, "probe", "misbehave"), "api-3")
			return "the plugin speaks plugin API 3, and this Grodt speaks 2: rebuild it against SDK v2"
		}, true, nil, false},
	} {
		// Gone, then new, so that the server reads the spoilt folder as a whole once it is stable.
		if err := os.RemoveAll(filepath.Join(dir, "probe")); err != nil {
			t.Fatal(err)
		}
		waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.ID == "" })
		folder := installProbe(t, dir, "probe")
		want := step.spoil()
		matches := func(got string) bool {
			if step.prefix {
				return strings.HasPrefix(got, want)
			}
			return got == want
		}
		waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.ID != "" })

		if p := enable(t, c, "probe"); p.Status != "failed" || p.Error == nil || !matches(*p.Error) {
			t.Errorf("%s: enabling it answered %+v (error %v), want failed: %s", step.name, p, p.Error, want)
		}
		pid := ranPID(t, folder)
		if !step.started {
			if pid != 0 {
				t.Errorf("%s: the core ran it", step.name)
			}
		} else if pid == 0 {
			t.Errorf("%s: it did not run", step.name)
		} else {
			waitUntilGone(t, pid, "it was refused")
			clearRan(t, folder)
		}
		apitest.PostTransaction(t, c, apitest.DepositBody(a, today, "1", "EUR"))
		time.Sleep(2500 * time.Millisecond) // more than two syncs and the longest first backoff
		if ranPID(t, folder) != 0 {
			t.Errorf("%s: it was started again", step.name)
		}
		if p := pluginStatus(t, c, "probe"); p.Status != "failed" || p.Error == nil || !matches(*p.Error) {
			t.Errorf("%s: it is %+v (error %v) after a while, want still failed", step.name, p, p.Error)
		}
		if step.fix != nil { // without a restart, and without disabling and enabling it
			step.fix()
			waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
			defer waitUntilGone(t, callWhoami(t, c, "probe", nil).PID, "it was disabled")
		}
		c.Want("POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	}
}

// keepsAnswering asks the core for c's user every 100 ms, on a session of its own, until the function it returns is
// called. That function fails the test unless every answer was a 200 within 500 ms. It is also called when the test
// ends, which a goroutine must not outlive.
func keepsAnswering(t *testing.T, srv *server, c *client) func() {
	t.Helper()
	other := withSession(t, srv, apitest.SessionToken(t, c))
	stop, done := make(chan struct{}), make(chan time.Duration)
	var once sync.Once
	go func() {
		var slowest time.Duration
		for {
			select {
			case <-stop:
				done <- slowest
				return
			case <-time.After(100 * time.Millisecond):
			}
			start := time.Now()
			resp, err := other.HTTP.Get(srv.URL + "/api/v1/me")
			took := time.Since(start)
			if err != nil {
				t.Errorf("GET /api/v1/me meanwhile: %v", err)
				continue
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET /api/v1/me meanwhile = %d, want 200", resp.StatusCode)
			}
			slowest = max(slowest, took)
		}
	}()
	end := func() {
		once.Do(func() {
			close(stop)
			slowest := <-done
			if slowest > 500*time.Millisecond {
				t.Errorf("the core answered GET /api/v1/me in %s at the slowest meanwhile, want at most 500ms", slowest)
			}
			t.Logf("meanwhile the core answered GET /api/v1/me in %s at the slowest", slowest)
		})
	}
	t.Cleanup(end)
	return end
}

// callRoute calls the route of the plugin id as c's user, like c.do but without failing the test, so that it can
// run in a goroutine of its own. It returns the status, the error the core answered and how long the call took.
func callRoute(c *client, id, route string) (int, apitest.ErrorBody, time.Duration, error) {
	start := time.Now()
	status, raw, _, err := c.Send("POST", "/api/v1/plugins/"+id+"/routes/"+route, nil)
	var e apitest.ErrorBody
	if err == nil && status != http.StatusOK {
		err = json.Unmarshal(raw, &e)
	}
	return status, e, time.Since(start), err
}

// failedNaming checks that a call answered 502 plugin_failed naming the plugin id, with the message want.
// failedNaming checks that a call failed with 502 plugin_failed naming id, and that its message begins with want: the
// beginning is all the test checks where the rest of the message is a library's, not Grodt's.
func failedNaming(t *testing.T, call string, status int, e apitest.ErrorBody, err error, id, want string) {
	t.Helper()
	if err != nil || status != http.StatusBadGateway || e.Error.Code != "plugin_failed" || e.Error.PluginID == nil ||
		*e.Error.PluginID != id || !strings.HasPrefix(e.Error.Message, want) {
		t.Errorf("%s = %d %+v (%v), want 502 plugin_failed naming %s: %q", call, status, e, err, id, want)
	}
}

// waitForRestart waits until the process pid of the plugin id is gone, and returns when that was, after it waits
// until the plugin runs again in a new process, whose error must say that the old one was killed for why.
func waitForRestart(t *testing.T, c *client, id string, pid int, why string) (gone time.Time) {
	t.Helper()
	waitUntilGone(t, pid, why)
	gone = time.Now()
	// The core notices the exit a little later, and starts the plugin again after a backoff.
	var p api.Plugin
	apitest.Eventually(t, 5*time.Second, id+" to run again after its process was gone", func() (bool, string) {
		p = pluginStatus(t, c, id)
		return p.Status == "running" && p.Error != nil, fmt.Sprintf("%+v (error %v)", p, p.Error)
	})
	if want := "its process exited (killed: " + why + ") and was restarted"; p.Error == nil || *p.Error != want {
		t.Errorf("%s running again has error %v, want %q", id, p.Error, want)
	}
	if w := callWhoami(t, c, id, nil); w.PID == pid {
		t.Errorf("%s runs as process %d after it was killed, want a new one", id, pid)
	}
	return gone
}

// Every call has a timeout. A call that hangs idle is left alone after it; a process whose every
// running call timed out and that keeps using the CPU loops, and is killed and restarted.
// answer latency under load: it checks the core keeps answering while a plugin hangs
func TestAHangingCallTimesOutAndALoopingPluginIsKilledWhileTheRestKeepsWorking(t *testing.T) {
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	installProbe(t, dir, "prices")
	srv, c := start(t)
	enable(t, c, "probe")
	enable(t, c, "prices")
	looping, hanging := callWhoami(t, c, "probe", nil), callWhoami(t, c, "prices", nil)
	stop := keepsAnswering(t, srv, c)

	type answer struct {
		status int
		e      apitest.ErrorBody
		took   time.Duration
		err    error
	}
	hang, other := make(chan answer), withSession(t, srv, apitest.SessionToken(t, c))
	go func() {
		var a answer
		a.status, a.e, a.took, a.err = callRoute(other, "prices", "hang")
		hang <- a
	}()
	status, e, took, err := callRoute(c, "probe", "loop")
	timedOut := time.Now()
	failedNaming(t, "the looping call", status, e, err, "probe", "The plugin failed: probe did not answer within 10s")
	h := <-hang
	failedNaming(t, "the hanging call", h.status, h.e, h.err, "prices", "The plugin failed: prices did not answer within 10s")
	for _, d := range []time.Duration{took, h.took} {
		if d < 10*time.Second || d > 11*time.Second {
			t.Errorf("a call answered after %s, want after its 10s timeout", d)
		}
	}

	killed := waitForRestart(t, c, "probe", looping.PID, "every call it ran had timed out, and it kept using the CPU").Sub(timedOut)
	t.Logf("the looping probe was gone %s after its call timed out", killed)
	if killed > 3500*time.Millisecond {
		t.Errorf("the looping probe was gone %s after its call timed out, want about 2s", killed)
	}
	if w := callWhoami(t, c, "prices", nil); w.PID != hanging.PID {
		t.Errorf("prices runs as process %d after its call hung, want still %d: an idle call is left alone", w.PID, hanging.PID)
	}
	stop()
}

// A process that does not answer its health check, every second, within 2 s is killed and restarted.
// answer latency under load: it checks the core keeps answering while a plugin is killed
func TestAPluginThatDoesNotAnswerItsHealthCheckIsKilledAndRestarted(t *testing.T) {
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)
	stop := keepsAnswering(t, srv, c)

	c.Want("POST", "/api/v1/plugins/probe/routes/stop", nil, http.StatusOK)
	stopped := time.Now().Add(100 * time.Millisecond) // it stops 100 ms after it answered
	killed := waitForRestart(t, c, "probe", before.PID, "it did not answer its health check within 2s").Sub(stopped)
	t.Logf("the stopped probe was gone %s after it stopped", killed)
	if killed > 3500*time.Millisecond {
		t.Errorf("the stopped probe was gone %s after it stopped, want at most about 3s", killed)
	}
	stop()
}

// go-plugin forgets how to reach the core's service on the broker when the plugin has not dialled it within 5 s of
// its start, so the SDK dials it at once: a plugin whose first call back to the core comes later is answered, and is
// not killed for its health check meanwhile.
// answer latency under load: it checks the core keeps answering a late call
func TestAPluginsFirstCallBackToTheCoreLongAfterItStartedIsAnsweredAndItKeepsRunning(t *testing.T) {
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	enable(t, c, "probe")
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	started := ranPID(t, folder)

	time.Sleep(6 * time.Second)
	apitest.Equal(t, "probe's process after it started", callWhoami(t, c, "probe", nil).PID, started)
	if p := pluginStatus(t, c, "probe"); p.Status != "running" || p.Error != nil {
		t.Errorf("probe is %s with error %v, want running without one", p.Status, p.Error)
	}
}

// go-plugin stops reading a plugin's raw standard output after a line longer than 64 KB, and the plugin would block
// on its next write to it, so the core kills it at once.
// answer latency under load: it checks the core keeps answering while a plugin writes
func TestALongLineOnAPluginsRawStandardOutputDoesNotBlockTheCoreAndRestartsThePlugin(t *testing.T) {
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)
	stop := keepsAnswering(t, srv, c)

	why := "it wrote a line longer than 64 KB to its raw standard output"
	status, e, took, err := callRoute(c, "probe", "long-line")
	failedNaming(t, "the call that writes a long line", status, e, err, "probe", "The plugin failed: probe was killed: "+why)
	if took > 2*time.Second {
		t.Errorf("the call that writes a long line answered after %s, want at once", took)
	}
	waitForRestart(t, c, "probe", before.PID, why)
	stop()
}

// Garbage on a plugin's standard output and error, through go-plugin's streams or the raw fds 1 and 2, is survived.
// Garbage in its connection makes the connection leave READY, which restarts the plugin, so that its streams of
// standard output and error, which go-plugin ends for good with the connection, are fresh.
func TestGarbageOnAPluginsOutputIsSurvivedAndInItsConnectionRestartsIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)
	stop := keepsAnswering(t, srv, c)

	for _, route := range []string{"garbage-out", "chatter"} {
		c.Want("POST", "/api/v1/plugins/probe/routes/"+route, nil, http.StatusOK)
	}
	time.Sleep(1500 * time.Millisecond) // more than a health check
	if p := pluginStatus(t, c, "probe"); p.Status != "running" || p.Error != nil {
		t.Errorf("probe is %+v (error %v) after garbage on its output, want running", p, p.Error)
	}
	apitest.Equal(t, "probe's process after garbage on its output", callWhoami(t, c, "probe", nil).PID, before.PID)

	if status, e, _, err := callRoute(c, "probe", "garbage-conn"); err != nil || status < 500 || e.Error.PluginID == nil ||
		*e.Error.PluginID != "probe" {
		t.Errorf("the call that writes garbage into the connection = %d %+v (%v), want an error naming probe", status, e, err)
	}
	waitForRestart(t, c, "probe", before.PID, "its connection to the core dropped")
	if status, _, took, err := callRoute(c, "probe", "chatter"); err != nil || status != http.StatusOK {
		t.Errorf("route chatter after the restart = %d (%v), want 200", status, err)
	} else {
		t.Logf("1 MB to standard output and error took %s after the restart", took)
	}
	stop()
}

// A handler's own error is the call's, even one that wraps a gRPC status such as Unavailable, which the core would
// take for its process being gone: the call fails, and the plugin keeps running in the same process.
func TestAHandlersErrorWithATransportsCodeLeavesThePluginRunning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	_, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)

	status, e, _, err := callRoute(c, "probe", "unavailable")
	failedNaming(t, "the call whose handler fails with Unavailable", status, e, err, "probe", "The plugin failed: fetch:")
	time.Sleep(1500 * time.Millisecond) // longer than the core waits to restart a process a call found unreachable
	apitest.Equal(t, "probe's process after the handler failed", callWhoami(t, c, "probe", nil).PID, before.PID)
	if p := pluginStatus(t, c, "probe"); p.Status != "running" || p.Error != nil {
		t.Errorf("probe is %s with error %v, want running without one", p.Status, p.Error)
	}
}
