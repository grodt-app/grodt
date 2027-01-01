package screens

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/updater"
)

// TestVersionMapsTheUpdaterStatus maps an updater status (or the error of asking it) onto what the Version page
// shows: the running version is always this Grodt's, a newer release gets its tag and GitHub page, and the times are
// formatted as the screen shows them.
func TestVersionMapsTheUpdaterStatus(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	checkedAt := time.Date(2026, 1, 31, 8, 30, 0, 0, time.UTC)
	lastAt := time.Date(2026, 1, 30, 9, 0, 0, 0, time.UTC)
	f := format.For("en-GB")
	last := func(outcome, message, logs string) *api.ServerUpdateResult {
		return &api.ServerUpdateResult{Outcome: outcome, Message: message, Logs: logs,
			Time: f.RelativeDateTime(lastAt, time.UTC, now)}
	}
	for _, c := range []struct {
		name string
		st   updater.Status
		err  error
		want api.ServerUpdate
	}{
		{
			name: "no updater answers",
			st:   updater.Status{},
			err:  updater.ErrUnavailable,
			want: api.ServerUpdate{Mode: "off", Running: "v0.18.0",
				Command: "docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh"},
		},
		{
			name: "the updater could not answer",
			st:   updater.Status{},
			err:  errors.New("boom"),
			want: api.ServerUpdate{Mode: "updater", Running: "v0.18.0",
				CheckError: new("The updater could not answer: boom")},
		},
		{
			name: "compose",
			st:   updater.Status{Compose: true},
			want: api.ServerUpdate{Mode: "compose", Running: "v0.18.0",
				Command: "docker compose pull && docker compose up -d"},
		},
		{
			name: "a newer release, checked, with a last update",
			st: updater.Status{Running: "v0.0.0", Latest: new("0.18.1"), CheckedAt: &checkedAt,
				Last: &updater.Result{Outcome: "rolled_back", Message: "It came back broken.", Logs: "log lines", At: lastAt}},
			want: api.ServerUpdate{Mode: "updater", Running: "v0.18.0",
				Latest:  &api.ServerRelease{Tag: "v0.18.1", URL: "https://github.com/grodt-app/grodt/releases/tag/v0.18.1"},
				Checked: new(f.RelativeDateTime(checkedAt, time.UTC, now)),
				Last:    last("rolled_back", "It came back broken.", "log lines")},
		},
		{
			name: "no newer release",
			st:   updater.Status{Updating: true, CheckError: new("The registry is unreachable.")},
			want: api.ServerUpdate{Mode: "updater", Running: "v0.18.0", Updating: true,
				CheckError: new("The registry is unreachable.")},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := Version(c.st, c.err, "v0.18.0", f, time.UTC, now)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Version = %+v\nwant     %+v", got, c.want)
			}
		})
	}
}
