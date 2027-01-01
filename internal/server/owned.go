package server

import (
	"net/http"
	"uuid"
)

// Helpers for the resources a user owns, such as brokerages and accounts.

// pathID is the {id} of r's path; false when it is not a UUID, which names nothing.
func pathID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	return id, err == nil
}
