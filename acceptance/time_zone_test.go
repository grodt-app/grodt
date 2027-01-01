package acceptance

import (
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
)

// A plugin reads its owner's time zone through Call.TimeZone (plugin trial F14): the IANA name of a user who
// chose one, and "" for one who has none yet. The probe serves it as the route time-zone, and to a job's call too (see
// testdata/probe).
func TestAPluginReadsItsOwnersTimeZone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	srv, adam := start(t)
	enable(t, adam, "probe")
	apitest.Equal(t, "the time zone of a user who has none", route[string](t, adam, "probe", "time-zone", nil), "")
	apitest.SetTimeZone(t, adam, "Europe/Budapest")
	apitest.Equal(t, "the time zone", route[string](t, adam, "probe", "time-zone", nil), "Europe/Budapest")

	eve := user(t, srv, "Eve")
	enable(t, eve, "probe")
	apitest.Equal(t, "Eve's time zone, who has none", route[string](t, eve, "probe", "time-zone", nil), "")
	apitest.SetTimeZone(t, eve, "America/New_York")
	apitest.Equal(t, "Eve's time zone", route[string](t, eve, "probe", "time-zone", nil), "America/New_York")
}
