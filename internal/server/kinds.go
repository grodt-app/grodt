package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Plugin-valued instrument kinds: a plugin declares a kind in its manifest, owns it once it is the
// first enabled for it, creates its instruments through the ledger, and values every holding of it in one call per
// figure request.

// valuationTimeout is how long a figure request waits for a plugin's valuation.
const valuationTimeout = 5 * time.Second

// claimKinds gives each instrument kind that the enabled plugins found declare, and that no plugin owns yet, to the
// first of them that declares it, in the order of their folders (ledger.ClaimKinds). A plugin is enabled once someone
// enabled or confirmed its manifest as it is (plugins.Snapshot.Enabled), so an update's new kind waits for its
// confirmation. syncPlugins calls it as soon as a plugin is enabled, so a kind goes to the first plugin enabled for it.
func (s *Server) claimKinds(ctx context.Context, enabled []plugins.Found) error {
	var claims []ledger.KindClaim
	for _, f := range enabled {
		for _, kind := range slices.Sorted(maps.Keys(f.Manifest.InstrumentKinds)) {
			claims = append(claims, ledger.KindClaim{Kind: kind, Plugin: f.Folder})
		}
	}
	return s.ledger.ClaimKinds(ctx, claims)
}

// instrumentMethod answers the SDK call "instrument" of the plugin c.Plugin in a call for c.Owner: it creates an
// instrument of a kind the plugin owns, or finds the one that exists, and answers its id.
func (s *Server) instrumentMethod(ctx context.Context, c plugins.Caller, req wire.InstrumentRequest) (any, error) {
	i, err := s.ledger.CreateKindInstrument(ctx, c.Plugin, c.Owner, req.Kind, req.Symbol, req.Exchange, req.Name, req.Currency)
	var invalid ledger.Invalid
	if errors.As(err, &invalid) {
		var parts []string
		for _, field := range slices.Sorted(maps.Keys(invalid)) {
			parts = append(parts, field+": "+invalid[field])
		}
		return nil, errors.New("the instrument is not valid: " + strings.Join(parts, " "))
	}
	if err != nil {
		return nil, err
	}
	return wire.Instrument{ID: i.String()}, nil
}

// assetClass is the asset class the manifest of the plugin plugin, as the newest scan of the plugin folder read it,
// gives its kind kind (figures.Reader.AssetClass): "other" when it gives none, or the plugin is not in the folder. An
// asset class asks for nothing a user confirms, so it counts whether or not the plugin is enabled.
func (s *Server) assetClass(plugin, kind string) string {
	if f, ok := plugins.Lookup(*s.found.Load(), plugin); ok && f.Manifest != nil {
		if k, ok := f.Manifest.InstrumentKinds[kind]; ok {
			return k.Class()
		}
	}
	return "other"
}

// valueKind asks the plugin plugin to value req, positions of its kind kind, for owner (figures.Valuer): within
// valuationTimeout, and only while it is enabled for owner, as its manifest is now and confirmed, or for everyone. Its
// errors say why there is no answer, naming the plugin.
func (s *Server) valueKind(ctx context.Context, owner uuid.UUID, plugin, kind string, req sdk.ValuationRequest) (sdk.ValuationResult, error) {
	var res sdk.ValuationResult
	snap := s.snapshot()
	f, ok := snap.Lookup(plugin)
	if !ok {
		return res, fmt.Errorf("%s is not installed", plugin)
	}
	if enabled, _ := snap.For(f, owner); !enabled {
		return res, fmt.Errorf("%s is not enabled", plugin)
	}
	who := plugins.CallOwner(f.Manifest, owner)
	body, err := json.Marshal(req)
	if err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(ctx, valuationTimeout)
	defer cancel()
	out, err := s.host.Call(ctx, plugin, who, "kinds/"+kind+"/value", body)
	var failed plugins.HandlerError
	switch {
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded): // its time ran out, whatever it answered then
		return res, fmt.Errorf("%s did not answer within %s", plugin, valuationTimeout)
	case errors.Is(err, plugins.ErrNotRunning):
		return res, fmt.Errorf("%s is not running", plugin)
	case errors.Is(err, plugins.ErrNoHandler):
		return res, fmt.Errorf("%s does not value %s", plugin, kind)
	case errors.As(err, &failed): // the handler's own error, which names no plugin
		return res, fmt.Errorf("%s failed: %w", plugin, err)
	case err != nil: // the host's own, naming the plugin: it did not answer in time, or its process ended
		return res, err
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return res, fmt.Errorf("%s answered something that is not a valuation", plugin)
	}
	return res, nil
}
