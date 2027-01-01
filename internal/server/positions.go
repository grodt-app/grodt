package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk/wire"
)

// positionsMethod answers the SDK call "ledger.positions" of the plugin c.Plugin, in a call for c.Owner: owner's
// positions that hold units at the end of the request's date in instruments of the kinds that belong to the plugin, and
// no others (figures.Reader.Positions), each lot with the key the plugin's batch created its row under.
func (s *Server) positionsMethod(ctx context.Context, c plugins.Caller, req wire.PositionsRequest) (any, error) {
	if !api.IsDate(req.Date) {
		return nil, fmt.Errorf("ledger: %q is not a date as YYYY-MM-DD", req.Date)
	}
	positions, err := s.reader.Positions(ctx, *c.Owner, c.Plugin, req.Date)
	if err != nil {
		slog.Error("a plugin's read of its owner's positions failed", "plugin", c.Plugin, "err", err)
		return nil, errors.New("ledger: the core could not read the positions")
	}
	return wire.PositionsAnswer{Positions: positions}, nil
}

// heldInstrumentsMethod answers the SDK call "ledger.heldInstruments" of the plugin c.Plugin, in a call for c.Owner:
// the instruments of the kinds that belong to the plugin that owner ever held, and no others
// (figures.Reader.HeldInstruments), each with the first and the last date held.
func (s *Server) heldInstrumentsMethod(ctx context.Context, c plugins.Caller, _ []byte) (any, error) {
	held, err := s.reader.HeldInstruments(ctx, *c.Owner, c.Plugin)
	if err != nil {
		slog.Error("a plugin's read of the instruments its owner held failed", "plugin", c.Plugin, "err", err)
		return nil, errors.New("ledger: the core could not read the instruments held")
	}
	return wire.HeldInstrumentsAnswer{Instruments: held}, nil
}
