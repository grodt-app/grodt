package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
)

// trustNotice is said once, when a plugin is enabled, and must be confirmed. The web app shows the
// same words before it sends the confirmation.
const trustNotice = "A plugin is trusted code. Once enabled, it can read and change everything Grodt can, for every " +
	"user, and use the network and the server's files. Enable it only if you trust whoever made it."

// RunPlugins rescans the plugin folder and the plugin cache, keeps the plugin processes in step with them
// and with what is enabled, once a second until ctx ends: the plugins Manager's loop.
func (s *Server) RunPlugins(ctx context.Context) { s.plugins.Run(ctx) }

// Close stops every plugin process, so that none is left running: the server's shutdown.
func (s *Server) Close() { s.plugins.Close() }

// Plugins returns what the newest scan of the plugin folder and the plugin cache found.
func (s *Server) Plugins() []plugins.Found { return s.plugins.Plugins() }

// pluginUsers returns the ids of every user, as the plugins Manager's owners need them.
func (s *Server) pluginUsers(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := auth.UserIDs(ctx, s.db)
	if err != nil {
		return nil, err
	}
	owners := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		if owners[i], err = uuid.Parse(id); err != nil {
			return nil, err
		}
	}
	return owners, nil
}

// syncPluginJobs records the jobs of every plugin that runs in the scheduler, before their processes start, which is
// the plugins Manager's SyncJobs.
func (s *Server) syncPluginJobs(ctx context.Context, run []plugins.Found) error {
	byPlugin := map[string][]jobs.Job{}
	for _, f := range run {
		byPlugin[f.Folder] = s.pluginJobs(f.Folder, f.Manifest)
	}
	return s.jobs.SetPluginJobs(ctx, byPlugin)
}

// pluginInstalls returns every install as the plugin list reads it, by plugin id, which is the plugins Manager's
// Installs.
func (s *Server) pluginInstalls(ctx context.Context) ([]plugins.Install, error) {
	rows, err := s.installs.Rows(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]plugins.Install, len(rows))
	for i, in := range rows {
		repo, tag := in.Repo, in.Tag
		all[i] = plugins.Install{ID: in.PluginID, Version: in.Version, Source: api.PluginSource{Kind: "github",
			Repo: &repo, Tag: &tag, LatestTag: in.LatestTag, LatestVersion: in.LatestVersion, CheckError: in.CheckError,
			TokenSet: in.TokenSet}}
	}
	return all, nil
}

// pluginFailure is why the sync could not fill the plugin id's install in the cache, and whether it recorded one, which
// is the plugins Manager's Failure.
func (s *Server) pluginFailure(id string) (string, bool) {
	failure, ok := s.installs.Failure(id)
	return failure.Message, ok
}

// snapshot returns the snapshot readers use: the newest scan and the newest write, as this server left them.
func (s *Server) snapshot() plugins.Snapshot { return s.plugins.Snapshot() }

// pluginItems returns the plugins of the plugin folder as u sees them, and what each was read from. An install this
// server's cache does not hold, or holds damaged and could not refill, is an item of its own, unavailable, with why.
func (s *Server) pluginItems(ctx context.Context, u user) ([]api.Plugin, []plugins.Found, error) {
	snap := s.snapshot()
	found := snap.Found()
	installs, err := s.pluginInstalls(ctx)
	if err != nil {
		return nil, nil, err
	}
	failing := make(map[string]string)
	for _, in := range installs {
		if failure, failed := s.installs.Failure(in.ID); failed {
			failing[in.ID] = failure.Message
		}
	}
	host := make(map[string]plugins.HostState, len(found))
	for _, f := range found {
		status, reason := s.host.Status(f.Folder)
		host[f.Folder] = plugins.HostState{Status: status, Error: reason, SDKVersion: s.host.SDKVersion(f.Folder)}
	}
	return plugins.Items(snap, found, u.ID, installs, failing, host), found, nil
}

// pluginItem returns the plugin id as the request's user sees it, with its manifest (nil when this server's cache
// does not hold it). Its error is errNotFound when neither the plugin folder nor an install has it.
func (s *Server) pluginItem(r *http.Request, id string) (p api.Plugin, m *sdk.Manifest, err error) {
	items, found, err := s.pluginItems(r.Context(), currentUser(r))
	if err != nil {
		return p, nil, err
	}
	for _, item := range items {
		if item.ID != id {
			continue
		}
		if f, ok := plugins.Lookup(found, id); ok && f.Err == nil {
			m = f.Manifest
		}
		return item, m, nil
	}
	return p, nil, errNotFound
}

// getPlugins lists the plugins in the plugin folder.
func (s *Server) getPlugins(w http.ResponseWriter, r *http.Request) error {
	items, _, err := s.pluginItems(r.Context(), currentUser(r))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Plugin]{Items: items})
	return nil
}

// postPluginEnable enables a plugin for the user, or, when it serves the whole installation, for everyone.
// It needs the trust notice confirmed. The plugin's process starts at once. For a plugin already
// enabled, it confirms what its manifest asks for now. It refreshes the snapshot.
func (s *Server) postPluginEnable(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginEnable
	if err := decodeOptionalBody(w, r, &req); err != nil {
		return err
	}
	u := currentUser(r)
	p, m, err := s.pluginItem(r, r.PathValue("id"))
	if err != nil {
		return err
	}
	switch {
	case m == nil:
		return conflict("", "This plugin's manifest is not valid, so it cannot be enabled.")
	case req.Acknowledged == nil || !*req.Acknowledged:
		return newError(http.StatusPreconditionRequired, "confirmation_required", trustNotice, nil)
	case req.Revision != nil && *req.Revision != p.Revision: // the user was shown another manifest
		return pluginError(http.StatusConflict, "conflict", "This plugin changed since it was shown: look at it again before you confirm it.", p.ID)
	}
	owner := plugins.CallOwner(m, u.ID)
	// Enabling again confirms what the manifest asks for now.
	if err := plugins.Enable(r.Context(), s.db, p.ID, owner, plugins.Asks(m)); err != nil {
		return err
	}
	if err := s.plugins.Refresh(r.Context()); err != nil {
		return err
	}
	return s.answerSynced(w, r, p.ID)
}

// postPluginDisable disables a plugin for the user, or, when it serves the whole installation, for everyone.
// Its process stops once nobody has it enabled. It refreshes the snapshot.
func (s *Server) postPluginDisable(w http.ResponseWriter, r *http.Request) error {
	if err := decodeOptionalBody(w, r, &struct{}{}); err != nil {
		return err
	}
	u := currentUser(r)
	p, _, err := s.pluginItem(r, r.PathValue("id"))
	if err != nil {
		return err
	}
	owner := &u.ID
	if p.Installation {
		owner = nil
	}
	// Its runs not being called are dropped: the owner's, and every run once nobody has it enabled.
	if err := db.BeginFunc(r.Context(), s.db, func(tx *db.Tx) error {
		if err := plugins.Disable(r.Context(), tx, p.ID, owner); err != nil {
			return err
		}
		return jobs.DropWaitingRuns(r.Context(), tx, p.ID, owner)
	}); err != nil {
		return err
	}
	if err := s.plugins.Refresh(r.Context()); err != nil {
		return err
	}
	return s.answerSynced(w, r, p.ID)
}

// answerSynced brings the plugin processes in step with what is enabled, then answers with the plugin id.
func (s *Server) answerSynced(w http.ResponseWriter, r *http.Request, id string) error {
	if err := s.plugins.Sync(r.Context()); err != nil {
		return err
	}
	p, _, err := s.pluginItem(r, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// postPluginRoute calls a route of an enabled plugin with the request's JSON body, and answers with the plugin's
// JSON answer. The call is for the user, or for the whole installation when the plugin serves it.
func (s *Server) postPluginRoute(w http.ResponseWriter, r *http.Request) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || len(body) > 0 && !json.Valid(body) {
		return newError(http.StatusBadRequest, "bad_request", "The request is not valid: the body must be JSON of at most 1 MB.", nil)
	}
	if len(body) == 0 {
		body = nil
	}
	out, _, err := s.callPlugin(r, "routes/"+r.PathValue("route"), body)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(out)
	return nil
}

// callPlugin calls the handler of the path's plugin with body for the request's user, or for the whole installation
// when the plugin serves it, within the request context's deadline (the host's CallTimeout without one), and returns
// its JSON answer and the plugin's id. Its error says why there is no answer, as when the plugin is not enabled for
// the user, has no such handler, is not running or failed.
func (s *Server) callPlugin(r *http.Request, handler string, body []byte) (out []byte, id string, err error) {
	p, _, err := s.pluginItem(r, r.PathValue("id"))
	if err != nil {
		return nil, "", err
	}
	if p.Status == "invalid" || p.Status == "disabled" { // one that needs setup is called: it decides what it can do
		return nil, "", errNotFound
	}
	if p.Status == "unconfirmed" { // its process may run for someone who confirmed
		return nil, "", pluginError(http.StatusServiceUnavailable, "plugin_unavailable", "This plugin was updated and asks for more than was confirmed: enable it again on the Plugins page.", p.ID)
	}
	var owner *uuid.UUID
	if !p.Installation {
		owner = new(currentUser(r).ID)
	}
	out, err = s.host.Call(r.Context(), p.ID, owner, handler, body)
	switch {
	case errors.Is(err, plugins.ErrNotRunning):
		return nil, "", pluginError(http.StatusServiceUnavailable, "plugin_unavailable", "This plugin is enabled but not running.", p.ID)
	case errors.Is(err, plugins.ErrNoHandler):
		return nil, "", errNotFound
	case err != nil:
		return nil, "", pluginError(http.StatusBadGateway, "plugin_failed", "The plugin failed: "+err.Error(), p.ID)
	case !json.Valid(out):
		return nil, "", pluginError(http.StatusBadGateway, "plugin_failed", "The plugin answered with something that is not JSON.", p.ID)
	default:
		return out, p.ID, nil
	}
}

// pluginError is the error caused by the plugin id, which the error names.
func pluginError(status int, code, message, id string) *apiError {
	return &apiError{status: status, detail: api.ErrorDetail{Code: code, Message: message, PluginID: &id}}
}
