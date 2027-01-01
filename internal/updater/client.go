package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// ErrUnavailable reports that no updater is reachable on the socket: it is missing, or it refuses the connection.
var ErrUnavailable = errors.New("the updater is not running")

// RefusedError is an update the updater refused, with its message.
type RefusedError struct {
	Message string
}

func (e *RefusedError) Error() string { return e.Message }

// Client is Grodt's side of the updater socket.
type Client struct {
	Socket string
}

// Status asks the updater for its status.
func (c Client) Status(ctx context.Context) (Status, error) {
	var st Status
	err := c.do(ctx, http.MethodGet, "/v1/status", 5*time.Second, &st)
	return st, err
}

// Check asks the updater to check the registry now, and returns the status after checking.
func (c Client) Check(ctx context.Context) (Status, error) {
	var st Status
	err := c.do(ctx, http.MethodPost, "/v1/check", 30*time.Second, &st)
	return st, err
}

// Update asks the updater to start updating to the newest release. A refusal is a *RefusedError.
func (c Client) Update(ctx context.Context) (Status, error) {
	var st Status
	err := c.do(ctx, http.MethodPost, "/v1/update", 5*time.Second, &st)
	return st, err
}

func (c Client) do(ctx context.Context, method, path string, timeout time.Duration, out *Status) error {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	transport := socketTransport(c.Socket)
	transport.DisableKeepAlives = true
	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(ctx, method, "http://updater"+path, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return parent.Err()
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ctx.Err()
		}
		return ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted:
		return json.NewDecoder(resp.Body).Decode(out)
	case http.StatusConflict:
		var refusal Refusal
		if err := json.NewDecoder(resp.Body).Decode(&refusal); err != nil {
			return err
		}
		return &RefusedError{Message: refusal.Message}
	case http.StatusServiceUnavailable:
		var refusal Refusal
		if err := json.NewDecoder(resp.Body).Decode(&refusal); err != nil {
			return fmt.Errorf("the updater answered %d", resp.StatusCode)
		}
		return errors.New(refusal.Message)
	default:
		return fmt.Errorf("the updater answered %d", resp.StatusCode)
	}
}
