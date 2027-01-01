package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// TestCore answers the SDK calls of the handlers Run calls: the core method, such as "setting", and its JSON body,
// null for none. It returns what the core answers, which Run reads into the call's answer through JSON.
type TestCore func(ctx context.Context, method string, body json.RawMessage) (any, error)

// Run calls a plugin's handlers in this process, with core answering their SDK calls: for sdk/sdktest; Serve is the
// plugin's main.
func Run(register func(*Plugin), core TestCore) *Runner {
	p := &Plugin{handlers: map[string]Handler{}, running: map[*Call]bool{}, connected: make(chan struct{}), test: core}
	register(p)
	return &Runner{p: p}
}

// Runner is a plugin Run started and did not serve, whose handlers a test calls with Call.
type Runner struct{ p *Plugin }

// Handlers returns the names of the handlers the plugin registered, sorted, such as "views/home" and "actions/save".
func (r *Runner) Handlers() []string {
	names := make([]string, 0, len(r.p.handlers))
	for name := range r.p.handlers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// CheckManifest returns an error naming the handlers the plugin's manifest in dir names and the plugin does not
// register: nil when it names none, or dir has no manifest. Serve refuses to start with it, reading the plugin's
// folder; sdktest runs it for the test's.
func (r *Runner) CheckManifest(dir string) error { return r.p.unregistered(dir) }

// Call calls the handler, such as "views/home", with body, as the core calls it, and returns the handler's result as
// JSON: the call has no owner and no token, and its SDK calls go to the TestCore. A handler's error comes back as it
// is, not as a gRPC status; when it returns one and the call's context is done, the context's error does.
func (r *Runner) Call(ctx context.Context, handler string, body any) (out json.RawMessage, err error) {
	h, ok := r.p.handlers[handler]
	if !ok {
		return nil, fmt.Errorf("the plugin has no %s", handler)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, fmt.Errorf("panic in %s: %v", handler, p)
		}
	}()
	result, err := h(&Call{Context: ctx, plugin: r.p}, b)
	if err != nil && ctx.Err() != nil { // the call ran out of time or was cancelled: the core's to report, not the handler's
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(result)
}
