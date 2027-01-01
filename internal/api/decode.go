package api

import (
	"io"

	"github.com/grodt-app/grodt/sdk/strict"
)

// The strict decoder is the SDK's, so that the plugin build tool reads manifests as the core does.

// Decode reads one JSON object from r into v strictly; see strict.Decode.
func Decode(r io.Reader, v any) error { return strict.Decode(r, v) }

// DecodeError is a request value that does not match its type; see strict.DecodeError.
type DecodeError = strict.DecodeError

// Optional is a request field that can be left out, null, or a value; see strict.Optional.
type Optional[T any] = strict.Optional[T]
