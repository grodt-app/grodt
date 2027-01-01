package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/limits"
)

// A handler that returns an error has written nothing: handle writes its reply with writeErr. One that has written a
// success body returns nil.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

// apiError is an error a handler returns to have the API's error shape written.
type apiError struct {
	status int
	detail api.ErrorDetail
}

// Error returns the code and the message, for a log line.
func (e *apiError) Error() string { return e.detail.Code + ": " + e.detail.Message }

// newError is the error of a handler whose reply has status, code, message and fields.
func newError(status int, code, message string, fields map[string]string) *apiError {
	return &apiError{status: status, detail: api.ErrorDetail{Code: code, Message: message, Fields: fields}}
}

// errNotFound answers that the address names nothing: also for another user's resource and a malformed id.
var errNotFound = newError(http.StatusNotFound, "not_found", "There is nothing at this address.", nil)

// invalid is the validation_failed error of a request whose fields are not valid. fields holds a message for each
// field that is not valid, keyed by the request field's path, as in a request type of internal/api.
func invalid(fields map[string]string) *apiError {
	return newError(http.StatusUnprocessableEntity, "validation_failed", "Some fields are not valid.", fields)
}

// invalidField is invalid, with message on field.
func invalidField(field, message string) *apiError {
	return invalid(map[string]string{field: message})
}

// conflict is the error of a write that clashes with a uniqueness rule, with message also on field unless field is "".
func conflict(field, message string) *apiError {
	var fields map[string]string
	if field != "" {
		fields = map[string]string{field: message}
	}
	return newError(http.StatusConflict, "conflict", message, fields)
}

// errNoTimeZone is the error of a read that needs the user's today while they have no time zone.
var errNoTimeZone = newError(http.StatusUnprocessableEntity, "validation_failed", noTimeZone, nil)

// writeErr writes err: an *apiError as its reply, and any other error as an internal error, which is logged and says
// nothing about err to the client. auth.ErrGone writes nothing: the client went away.
func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrGone) {
		return
	}
	var e *apiError
	if errors.As(err, &e) {
		writeJSON(w, e.status, api.ErrorResponse{Error: e.detail})
		return
	}
	writeInternal(w, err)
}

// decodeBody decodes the request body strictly into v, a pointer to a request type from internal/api. Its error is a
// bad_request *apiError.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	err := api.Decode(http.MaxBytesReader(w, r.Body, 1<<20), v)
	if err == nil {
		return nil
	}
	var fields map[string]string
	var de *api.DecodeError
	if errors.As(err, &de) && de.Path != "" {
		fields = map[string]string{de.Path: de.Message}
	}
	return newError(http.StatusBadRequest, "bad_request", "The request is not valid: "+err.Error(), fields)
}

// decodeOptionalBody is decodeBody, except that a request without a body leaves v as it is, as {} would: a delete that
// needs nothing more sends none.
func decodeOptionalBody(w http.ResponseWriter, r *http.Request, v any) error {
	body := bufio.NewReader(r.Body)
	if _, err := body.Peek(1); err == io.EOF {
		return nil
	}
	r.Body = io.NopCloser(body)
	return decodeBody(w, r, v)
}

// owned runs load, which reads one row for the path's {id} and the logged-in user. Its error is errNotFound for a
// malformed id, and load's error as it is: load answers errNotFound for a missing row and another user's alike. A
// handler that changes a resource calls it before it reads the body, so that another user's id answers not_found
// whatever the body.
func owned[T any](r *http.Request, load func(ctx context.Context, id, owner uuid.UUID) (T, error)) (T, error) {
	var zero T
	id, ok := pathID(r)
	if !ok {
		return zero, errNotFound
	}
	v, err := load(r.Context(), id, currentUser(r).ID)
	if err != nil {
		return zero, err
	}
	return v, nil
}

// limit takes one of key in the window of size that now is in and, when that is over limit, sets Retry-After on w and
// returns rate_limited. Its error is take's as it is; nil when not limited.
func (s *Server) limit(w http.ResponseWriter, r *http.Request, key string, limit int, size time.Duration, now time.Time) error {
	retryAt, err := limits.Take(r.Context(), s.db, key, limit, size, now)
	if err != nil {
		return err
	}
	if retryAt.IsZero() {
		return nil
	}
	seconds := limits.RetryAfter(now, retryAt)
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	return newError(http.StatusTooManyRequests, "rate_limited", fmt.Sprintf("Too many attempts; try again in %d seconds.", seconds), nil)
}
