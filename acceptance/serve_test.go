package acceptance

import (
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/apitest"
)

// A server stopped with SIGTERM ends by itself: its loops stop, HTTP drains, its plugin processes are killed, and it
// exits with 0 after saying that it stopped.
func TestServeStopsInOrderOnSIGTERM(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, c := start(t)
	enable(t, c, "probe")
	w := callWhoami(t, c, "probe", nil)

	stopped := make(chan struct{})
	go func() {
		srv.stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(15 * time.Second):
		t.Fatalf("grodt serve did not exit within 15 s of SIGTERM")
	}
	apitest.Equal(t, "grodt serve's exit status", srv.exitCode(), 0)
	if out := srv.output(); !strings.Contains(out, "stopped") {
		t.Errorf("the server's log does not say it stopped:\n%s", out)
	}
	waitUntilGone(t, w.PID, "the server was stopped with SIGTERM")
}
