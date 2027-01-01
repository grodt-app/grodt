package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/batch"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/installs"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/storage"
)

// RunInstalls keeps this server's plugin cache in step with plugin_installs until ctx ends: the Manager's
// loop.
func (s *Server) RunInstalls(ctx context.Context) { s.installs.Run(ctx) }

// postPluginInstallsReleases lists a repository's releases from GitHub, newest first, prereleases included.
// The web app filters.
func (s *Server) postPluginInstallsReleases(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginRepoRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	releases, err := s.installs.Releases(r.Context(), req)
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusOK, releases)
	return nil
}

// postPluginPreview downloads a release's archive, checks it and runs nothing, and says what the plugin is and asks
// for.
func (s *Server) postPluginPreview(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginPreviewRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	preview, err := s.installs.Preview(r.Context(), req)
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusOK, preview)
	return nil
}

// getPluginDirectory lists the plugins the server finds on GitHub, the plugin directory.
func (s *Server) getPluginDirectory(w http.ResponseWriter, r *http.Request) error {
	items, err := s.installs.Directory(r.Context())
	if err != nil {
		return installsError(err)
	}
	if items == nil {
		items = []api.PluginListing{}
	}
	writeJSON(w, http.StatusOK, api.PluginDirectory{Items: items})
	return nil
}

// postPluginInstall downloads the previewed release again, checks that it is the previewed file, unpacks it into the
// plugin cache and records the install.
func (s *Server) postPluginInstall(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginInstallRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	installed, err := s.installs.Install(r.Context(), req, currentUser(r).ID)
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusCreated, installed)
	return nil
}

// postPluginInstallReleases lists the releases of an install's repository that are newer than the installed version,
// prereleases included. The web app filters.
func (s *Server) postPluginInstallReleases(w http.ResponseWriter, r *http.Request) error {
	if err := decodeOptionalBody(w, r, &struct{}{}); err != nil {
		return err
	}
	releases, err := s.installs.UpdateReleases(r.Context(), r.PathValue("id"))
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusOK, releases)
	return nil
}

// postPluginInstallPreview downloads a newer release of an installed plugin, checks it and runs nothing, and says what
// the plugin is and asks for beyond what the installed version asks.
func (s *Server) postPluginInstallPreview(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginUpdateRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	preview, err := s.installs.UpdatePreview(r.Context(), r.PathValue("id"), req)
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusOK, preview)
	return nil
}

// postPluginInstallUpdate downloads a newer release of an installed plugin again, checks that it is the previewed file,
// unpacks it into the plugin cache and records the new version.
func (s *Server) postPluginInstallUpdate(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginUpdateInstallRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	updated, err := s.installs.Update(r.Context(), r.PathValue("id"), req)
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusOK, updated)
	return nil
}

// putPluginInstallToken replaces or removes an install's token, whose password confirms it: an empty
// token removes it, so that a public repository needs none.
func (s *Server) putPluginInstallToken(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginTokenRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	if err := s.confirm(w, r, &req.Password, map[string]string{}); err != nil {
		return err
	}
	if err := s.installs.SetToken(r.Context(), r.PathValue("id"), req); err != nil {
		return installsError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// getPluginInstallData answers what removing the plugin id's install with "Also delete its data" would
// delete. A plugin that is no install answers 404.
func (s *Server) getPluginInstallData(w http.ResponseWriter, r *http.Request) error {
	data, err := s.installs.Data(r.Context(), r.PathValue("id"))
	if err != nil {
		return installsError(err)
	}
	writeJSON(w, http.StatusOK, data)
	return nil
}

// deletePluginInstall removes the plugin id's install, whose password confirms it: its token, this
// server's cached copy and, when the user asks for it and types the plugin's id, its own data, all but the install in
// one transaction. A plugin that is no install answers 404.
func (s *Server) deletePluginInstall(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginRemoveRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	// The password first: a wrong one removes nothing.
	if err := s.confirm(w, r, &req.Password, map[string]string{}); err != nil {
		return err
	}
	id := r.PathValue("id")
	if req.DeleteData && req.ConfirmID != id {
		return invalid(map[string]string{"confirmId": fmt.Sprintf("Type %s to delete its data.", id)})
	}
	// The plugin's own data is the core's, and goes with the install's row in the Manager's transaction.
	var deleteData func(*db.Tx) error
	if req.DeleteData {
		deleteData = func(tx *db.Tx) error {
			for _, delete := range []func(context.Context, *db.Tx, string) (int64, error){
				storage.DeletePlugin, batch.DeletePlugin, jobs.DeletePlugin,
				func(ctx context.Context, tx *db.Tx, id string) (int64, error) {
					return plugins.DeletePlugin(ctx, tx, id)
				},
			} {
				if _, err := delete(r.Context(), tx, id); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if err := s.installs.Remove(r.Context(), id, deleteData); err != nil {
		return installsError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// installsError is a failure of the installs Manager as the API's error: not_found for an install that is none, the
// validation error on the field the failure names, or the conflict when it says it clashes with what the server holds;
// nil for nil. Its Err is logged. A failure that is not one of its Errors is returned as it is.
func installsError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, db.ErrNoRows) {
		return errNotFound
	}
	var e *installs.Error
	if !errors.As(err, &e) {
		return err
	}
	if e.Err != nil {
		slog.Warn("GitHub could not be reached", "err", e.Err)
	}
	if e.Conflict {
		return conflict(e.Field, e.Message)
	}
	return invalidField(e.Field, e.Message)
}
