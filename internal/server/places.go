package server

import (
	"errors"

	"github.com/grodt-app/grodt/internal/places"
)

// placeError is err, the error of writing a brokerage or an account in places, as the API's answer; nil for nil.
func placeError(err error) error {
	var fields places.Invalid
	switch {
	case err == nil:
		return nil
	case errors.As(err, &fields):
		return invalid(fields)
	case errors.Is(err, places.ErrNameTaken):
		return conflict("name", err.Error())
	case errors.Is(err, places.ErrNoSuchBrokerage):
		return errNoSuchBrokerage
	case errors.Is(err, places.ErrNotFound):
		return errNotFound
	default:
		return err
	}
}
