package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/places"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/strict"
	"github.com/grodt-app/grodt/sdk/ui"
)

// Plugin views: a plugin's view answers blocks, which the core reads strictly,
// writes the values of in the user's format, and the web app draws in a frame naming the plugin; its
// actions answer results, which the frame follows.

// viewTimeout is how long a view call waits for its plugin: a panel is drawn inside a core screen, which must not
// wait long for it.
const viewTimeout = 5 * time.Second

// maxView is the most a view's answer may weigh.
const maxView = 1 << 20

// postPluginView calls the path's view of the plugin with the parameters in the body, {"params": {...}} (or none),
// and a live form's values ("values"), and answers its blocks, each value written as text in the user's format beside the value the plugin gave. A view
// the schema refuses answers 502 plugin_failed, whose message names the key.
func (s *Server) postPluginView(w http.ResponseWriter, r *http.Request) error {
	var req sdk.ViewRequest
	if err := decodeOptionalBody(w, r, &req); err != nil {
		return err
	}
	if err := checkPluginRequest(r, "view", req.Params, req.Values); err != nil {
		return err
	}
	if err := s.checkOwnValues(r, req.Params, req.Values); err != nil {
		return err
	}
	out, id, err := s.callPluginWithin(r, viewTimeout, "views/"+r.PathValue("view"), req)
	if err != nil {
		return err
	}
	if len(out) > maxView {
		return pluginError(http.StatusBadGateway, "plugin_failed", "The plugin's view is not valid: it is larger than 1 MB.", id)
	}
	tree, err := ui.ReadView(out)
	if err == nil {
		err = writeValues(tree, format.For(currentUser(r).Locale))
	}
	if err != nil {
		return pluginError(http.StatusBadGateway, "plugin_failed", "The plugin's view is not valid: "+err.Error()+".", id)
	}
	writeJSON(w, http.StatusOK, tree)
	return nil
}

// actionTimeout is how long an action call waits for its plugin: as long as a route's, since an action may write a
// batch to the ledger, and the user is waiting on a button rather than a screen.
const actionTimeout = 10 * time.Second

// postPluginAction runs the path's action of the plugin with the parameters, values and flow key in the body,
// {"params": {...}, "values": {...}, "flowKey": "..."} (or none), and answers its result, read strictly. A result the
// schema refuses answers 502 plugin_failed, whose message names the key.
func (s *Server) postPluginAction(w http.ResponseWriter, r *http.Request) error {
	var req sdk.ActionRequest
	if err := decodeOptionalBody(w, r, &req); err != nil {
		return err
	}
	if err := checkPluginRequest(r, "action", req.Params, req.Values); err != nil {
		return err
	}
	if err := ui.CheckFlowKey(req.FlowKey); err != nil {
		return decodeError(err)
	}
	if err := s.checkOwnValues(r, req.Params, req.Values); err != nil {
		return err
	}
	out, id, err := s.callPluginWithin(r, actionTimeout, "actions/"+r.PathValue("action"), req)
	if err != nil {
		return err
	}
	if len(out) > maxView {
		return pluginError(http.StatusBadGateway, "plugin_failed", "The plugin's action result is not valid: it is larger than 1 MB.", id)
	}
	result, err := ui.ReadActionResult(out)
	if err != nil {
		return pluginError(http.StatusBadGateway, "plugin_failed", "The plugin's action result is not valid: "+err.Error()+".", id)
	}
	writeJSON(w, http.StatusOK, result)
	return nil
}

// checkPluginRequest checks the parameters and the values of a call of the plugin's view or action, the path value
// named name, with 422 for the first that breaks the rules, and 404 for a name that cannot be addressed.
func checkPluginRequest(r *http.Request, name string, params, values map[string]string) error {
	err := ui.CheckParams("params", params)
	if err == nil {
		err = ui.CheckParams("values", values)
	}
	if err != nil {
		return decodeError(err)
	}
	if !ui.ValidName(r.PathValue(name)) {
		return errNotFound
	}
	return nil
}

// decodeError is 422 for err, a *strict.DecodeError of sdk/ui's checks, on its path.
func decodeError(err error) *apiError {
	var de *strict.DecodeError
	errors.As(err, &de)
	return invalid(map[string]string{de.Path: de.Message})
}

// checkOwnValues checks that each of params and of values under an account field's name (ui.AccountName) is the id of
// one of the user's accounts, and each under a portfolio field's (ui.PortfolioName) one of their portfolios, before a
// plugin is called with them: the web app offers only the user's own, and a plugin must never be handed another
// user's. Its error is 422 on params.<name> or values.<name> for the first, params first and then by name,
// that is not: another user's, an unknown one and one that is not an id alike, so that a refusal says nothing of
// another user's.
func (s *Server) checkOwnValues(r *http.Request, params, values map[string]string) error {
	if err := s.checkOwn(r, "params", params); err != nil {
		return err
	}
	return s.checkOwn(r, "values", values)
}

// checkOwn is checkOwnValues for one map, at, whose refusal is on at.<name>.
func (s *Server) checkOwn(r *http.Request, at string, values map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		var message string
		var exists func(uuid.UUID) (int64, error)
		switch {
		case ui.AccountName(name):
			message = "must be one of your accounts"
			exists = func(id uuid.UUID) (int64, error) {
				return places.OwnAccount(r.Context(), s.db, currentUser(r).ID, id)
			}
		case ui.PortfolioName(name):
			message = "must be one of your portfolios"
			exists = func(id uuid.UUID) (int64, error) {
				return places.OwnPortfolio(r.Context(), s.db, currentUser(r).ID, id)
			}
		default:
			continue
		}
		own := false
		if id, err := uuid.Parse(values[name]); err == nil {
			n, err := exists(id)
			if err != nil {
				return err
			}
			own = n != 0
		}
		if !own {
			return invalid(map[string]string{at + "." + name: message})
		}
	}
	return nil
}

// callPluginWithin calls handler of the path's plugin with req, waiting timeout at most, as callPlugin does.
func (s *Server) callPluginWithin(r *http.Request, timeout time.Duration, handler string, req any) ([]byte, string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, "", err
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	return s.callPlugin(r.WithContext(ctx), handler, body)
}

// getPluginUI answers what the plugins the user enabled add to the web app's places: their Add-transaction entries and
// their navigation entries, each by the plugins' names and then the entries'.
func (s *Server) getPluginUI(w http.ResponseWriter, r *http.Request) error {
	snap := s.snapshot()
	out := api.PluginUI{TransactionEntries: []api.TransactionEntry{}, Navigation: []api.NavigationEntry{}}
	for _, f := range enabledFor(snap, currentUser(r)) { // each plugin's entries follow by name
		for _, name := range slices.Sorted(maps.Keys(f.Manifest.TransactionEntries)) {
			e := f.Manifest.TransactionEntries[name]
			out.TransactionEntries = append(out.TransactionEntries, api.TransactionEntry{
				PluginID: f.Folder, Plugin: f.Manifest.Name, Entry: name, Label: e.Label, View: e.View})
		}
		for _, name := range slices.Sorted(maps.Keys(f.Manifest.Navigation)) {
			e := f.Manifest.Navigation[name]
			out.Navigation = append(out.Navigation, api.NavigationEntry{
				PluginID: f.Folder, Plugin: f.Manifest.Name, Entry: name, Label: e.Label, View: e.View})
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// writeValues sets the text of every value inside the words of t, read by ui.ReadView, to what the user is shown
// in f's format. A currency Grodt does not support is an error at its key.
func writeValues(t *ui.ReadTree, f format.Formatter) error {
	write := func(path string, v *sdk.Value) error {
		var text string
		switch {
		case v == nil, v.Text != nil:
			return nil
		case v.Amount != nil:
			if _, ok := api.Currencies[*v.Currency]; !ok {
				return &strict.DecodeError{Path: path + ".currency", Message: "must be a currency Grodt supports"}
			}
			text = f.Money(*v.Amount, *v.Currency)
		case v.Date != nil:
			text = f.Date(*v.Date)
		case v.Ratio != nil:
			text = f.Percent(*v.Ratio)
		case v.Number != nil:
			text = f.Quantity(*v.Number)
		}
		v.Text = &text
		return nil
	}
	return ui.Walk(t, func(path string, ps ui.PropSpec, v any) error {
		if ps.Kind != "words" {
			return nil
		}
		words, ok := v.(sdk.Words)
		if !ok {
			return nil
		}
		for i := range words {
			if err := write(path+"."+strconv.Itoa(i), &words[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

// holdingPanel returns the Holding panel of an instrument of kind, valued by the plugin plugin ("" for none), for the
// user u: nil unless the plugin is enabled for u and its manifest names a panel for the kind.
func (s *Server) holdingPanel(u user, plugin, kind string) *api.Panel {
	if plugin == "" {
		return nil
	}
	snap := s.snapshot()
	f, ok := snap.Lookup(plugin)
	if !ok {
		return nil
	}
	if enabled, _ := snap.For(f, u.ID); !enabled {
		return nil
	}
	if k, ok := f.Manifest.InstrumentKinds[kind]; ok && k.Panel != nil {
		return &api.Panel{PluginID: f.Folder, Plugin: f.Manifest.Name, View: *k.Panel}
	}
	return nil
}

// accountPanels returns the Account panels for the user u: one for each plugin enabled for u whose manifest names one,
// by the plugins' names.
func (s *Server) accountPanels(u user) []api.Panel {
	snap := s.snapshot()
	out := []api.Panel{}
	for _, f := range enabledFor(snap, u) {
		if f.Manifest.AccountPanel != nil {
			out = append(out, api.Panel{PluginID: f.Folder, Plugin: f.Manifest.Name, View: *f.Manifest.AccountPanel})
		}
	}
	return out
}

// enabledFor are the plugins of snap enabled for the user u, which have a manifest, by their names, then their
// folders, so that two plugins of one name keep an order: the order of what they add to the web app's places.
func enabledFor(snap plugins.Snapshot, u user) []plugins.Found {
	var out []plugins.Found
	for _, f := range snap.Found() {
		if enabled, _ := snap.For(f, u.ID); enabled {
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b plugins.Found) int {
		return cmp.Or(cmp.Compare(a.Manifest.Name, b.Manifest.Name), cmp.Compare(a.Folder, b.Folder))
	})
	return out
}
