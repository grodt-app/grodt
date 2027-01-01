package screens

import (
	"errors"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/updater"
)

// Version is what the Version page shows, from the updater's status st (or the error err of asking it): this Grodt's
// running version, the newest release newer than it, and how the last update ended, formatted in f and loc as of now.
// With no updater answering, it says how to update Grodt on the server instead.
func Version(st updater.Status, err error, running string, f format.Formatter, loc *time.Location, now time.Time) api.ServerUpdate {
	out := api.ServerUpdate{Running: running}
	switch {
	case errors.Is(err, updater.ErrUnavailable):
		out.Mode = "off"
		out.Command = "docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh"
		return out
	case err != nil:
		out.Mode = "updater"
		out.CheckError = new("The updater could not answer: " + err.Error())
		return out
	}
	if st.Compose {
		out.Mode = "compose"
		out.Command = "docker compose pull && docker compose up -d"
	} else {
		out.Mode = "updater"
	}
	if st.Latest != nil {
		tag := "v" + *st.Latest
		out.Latest = &api.ServerRelease{Tag: tag, URL: "https://github.com/grodt-app/grodt/releases/tag/" + tag}
	}
	out.CheckError = st.CheckError
	out.Updating = st.Updating
	if st.CheckedAt != nil {
		out.Checked = new(f.RelativeDateTime(*st.CheckedAt, loc, now))
	}
	if st.Last != nil {
		out.Last = &api.ServerUpdateResult{Outcome: st.Last.Outcome, Message: st.Last.Message, Logs: st.Last.Logs,
			Time: f.RelativeDateTime(st.Last.At, loc, now)}
	}
	return out
}
