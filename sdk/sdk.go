package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/grodt-app/grodt/sdk/internal/buildinfo"
	"github.com/grodt-app/grodt/sdk/internal/manifestfile"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Handler answers one call from the core. body is the call's JSON argument, null when there is none; the result is
// sent back as JSON. An error is shown to the user. A panic is recovered and reported as an error of this call only.
type Handler func(c *Call, body json.RawMessage) (any, error)

// handle returns a Handler that decodes the call's body into a T, the request the core sent, and calls f with it.
func handle[T any](f func(c *Call, req T) (any, error)) Handler {
	return func(c *Call, body json.RawMessage) (any, error) {
		var req T
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		return f(c, req)
	}
}

// Plugin is what a plugin registers its handlers on, in the function it gives Serve.
type Plugin struct {
	handlers map[string]Handler
	broker   *plugin.GRPCBroker

	dial      sync.Once
	connected chan struct{}    // closed when the dial to the core ended, with core or coreErr set
	core      *grpc.ClientConn // to the core's grodt.Core
	coreErr   error

	mu      sync.Mutex     // held only briefly, never across a blocking call
	running map[*Call]bool // the calls running, for Health

	test TestCore // the core of Run, nil for a plugin the core runs
}

// Route registers h as the plugin's route name, which the core calls on POST /api/v1/plugins/{id}/routes/{name}.
func (p *Plugin) Route(name string, h Handler) { p.handlers["routes/"+name] = h }

// Serve runs the plugin: register adds its handlers, then Serve answers the core until the core stops the plugin.
// The process also exits by itself when the core's process is gone, even if it was killed. It must be called from
// main; a plugin binary run by hand only says that the core starts it. It panics, before the core can call the plugin,
// when the plugin's manifest names a handler that register did not register: a job, a market-data provider, a kind's
// valuation or panel, a view a navigation entry, a transaction entry or the Account panel opens, or a backup
// destination (Plugin.Job, Plugin.MarketData, Plugin.InstrumentKind, Plugin.View, Plugin.BackupDestination).
func Serve(register func(p *Plugin)) {
	p := &Plugin{handlers: map[string]Handler{}, running: map[*Call]bool{}, connected: make(chan struct{})}
	register(p)
	if err := p.unregistered(os.Getenv("GRODT_PLUGIN_DIR")); err != nil {
		panic(err.Error())
	}
	go exitWithParent(os.Getppid())
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: wire.Handshake,
		Plugins:         plugin.PluginSet{wire.Name: &grpcPlugin{p: p}},
		GRPCServer:      plugin.DefaultGRPCServer,
	})
}

// unregistered returns an error naming the handlers the plugin's manifest in dir names and the plugin does not
// register: nil when it names none, or dir has no manifest or no GRODT_PLUGIN_DIR was set.
func (p *Plugin) unregistered(dir string) error {
	if dir == "" {
		return nil
	}
	_, b, err := manifestfile.ReadJSON(dir)
	if err != nil {
		return nil // the core read it before it started the plugin; it is gone or changing meanwhile
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil // as above: the core refuses a manifest it cannot read, so the plugin never starts
	}
	registered := func(name string) bool { _, ok := p.handlers[name]; return ok }
	var missing []string
	for _, key := range slices.Sorted(maps.Keys(m.Jobs)) {
		if !registered("jobs/" + key) {
			missing = append(missing, "jobs/"+key)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.MarketDataProviders)) {
		for _, step := range []string{"search", "code", "history"} {
			if !registered("market-data/" + id + "/" + step) {
				missing = append(missing, "market-data/"+id+"/"+step)
			}
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(m.InstrumentKinds)) {
		if !registered("kinds/" + kind + "/value") {
			missing = append(missing, "kinds/"+kind+"/value")
		}
		if panel := m.InstrumentKinds[kind].Panel; panel != nil && !registered("views/"+*panel) {
			missing = append(missing, "views/"+*panel)
		}
	}
	for _, entry := range slices.Sorted(maps.Keys(m.TransactionEntries)) {
		if view := m.TransactionEntries[entry].View; !registered("views/" + view) {
			missing = append(missing, "views/"+view)
		}
	}
	for _, entry := range slices.Sorted(maps.Keys(m.Navigation)) {
		if view := m.Navigation[entry].View; !registered("views/" + view) {
			missing = append(missing, "views/"+view)
		}
	}
	if m.AccountPanel != nil && !registered("views/"+*m.AccountPanel) {
		missing = append(missing, "views/"+*m.AccountPanel)
	}
	for _, id := range slices.Sorted(maps.Keys(m.BackupDestinations)) {
		for _, step := range []string{"put", "list", "get", "delete"} {
			if !registered("backup-destinations/" + id + "/" + step) {
				missing = append(missing, "backup-destinations/"+id+"/"+step)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	missing = slices.Compact(missing)
	return fmt.Errorf("the manifest names %s, which the plugin does not register", joinAnd(missing))
}

// joinAnd writes names as a list: "a", "a and b", "a, b and c".
func joinAnd(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// exitWithParent ends the process once its parent, the core, is gone: go-plugin leaves a plugin running when the core
// is killed. An orphan is given another parent, so a changed parent id means the core is gone.
func exitWithParent(parent int) {
	for range time.Tick(250 * time.Millisecond) {
		if os.Getppid() != parent {
			os.Exit(0)
		}
	}
}

// call answers grodt.Plugin/Call: it runs the handler a wire.CallRequest names.
func (p *Plugin) call(ctx context.Context, in []byte) (out []byte, err error) {
	var req wire.CallRequest
	if err := json.Unmarshal(in, &req); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	h, ok := p.handlers[req.Handler]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "the plugin has no %s", req.Handler)
	}
	p.connect(req.Core) // from a core that does not name it in Health
	c := &Call{Context: ctx, token: req.Token, plugin: p}
	p.mu.Lock()
	p.running[c] = true
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.running, c)
		p.mu.Unlock()
	}()
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "panic in %s: %v\n%s", req.Handler, r, debug.Stack())
			out, err = nil, status.Errorf(codes.Internal, "panic in %s: %v", req.Handler, r)
		}
	}()
	if len(req.Body) == 0 {
		req.Body = json.RawMessage("null")
	}
	result, err := h(c, req.Body)
	if err != nil && ctx.Err() != nil { // the call ran out of time or was cancelled: the core's to report, not the handler's
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	if err != nil { // never with the handler's own gRPC code, which the core would take for the transport's
		return nil, status.Error(codes.Unknown, err.Error())
	}
	return json.Marshal(result)
}

// health answers grodt.Plugin/Health: the calls running, those of them the core gave up on, the CPU time of the
// process, from which the core's loop watchdog tells a loop, and the SDK version the plugin was built with. The first
// one names the core's broker id, which it connects to.
func (p *Plugin) health(_ context.Context, in []byte) ([]byte, error) {
	var req wire.HealthRequest
	json.Unmarshal(in, &req) // a core that does not name it sends {}
	p.connect(req.Core)
	var h wire.Health
	p.mu.Lock()
	for c := range p.running {
		h.Calls++
		if c.Err() != nil {
			h.Abandoned++
		}
	}
	p.mu.Unlock()
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		return nil, err
	}
	h.CPU = time.Duration(u.Utime.Nano() + u.Stime.Nano())
	h.SDK = buildinfo.SDKVersion()
	return json.Marshal(h)
}

// connect dials the core's grodt.Core, served on the broker under id (0: not known yet), once and in the background:
// go-plugin drops the broker's connection info of an id that nobody dials within 5 s, so it is dialled as soon as the
// id is known, and Health never waits for it. The connection reconnects by itself if it drops, to
// the core's listener, which lives as long as the process.
func (p *Plugin) connect(id uint32) {
	if id == 0 {
		return
	}
	p.dial.Do(func() {
		go func() {
			p.core, p.coreErr = p.broker.Dial(id)
			close(p.connected)
		}()
	})
}

// Call is one call from the core. It is a context.Context, done when the call times out; a long handler must honour
// it. Its methods call back into the core, for the plugin and owner of this call only, and only while it runs: the
// core refuses them from a goroutine that outlives it.
type Call struct {
	context.Context
	token    string
	plugin   *Plugin
	location map[string]string
}

// Owner returns the id of the owner the call is for, or "" in a call for the whole installation.
func (c *Call) Owner() (string, error) {
	var o wire.Owner
	if err := c.callCore("owner", nil, &o); err != nil || o.Owner == nil {
		return "", err
	}
	return *o.Owner, nil
}

// Settings are the plugin's settings, declared in its manifest and set by a user on the Plugins page, once for the
// whole installation, so the same in every call, whichever owner it is for.
type Settings struct{ c *Call }

// Settings returns the plugin's settings.
func (c *Call) Settings() Settings { return Settings{c} }

// Location returns the settings of the backup location this call of a backup destination is for, by key. It
// is nil when the call carries none: a call that is not a backup destination's, a destination that declares no location
// settings, or an older core; a handler then reads its plugin's settings with Settings.
func (c *Call) Location() map[string]string { return c.location }

// Get returns the value of the setting key, which the manifest must declare: a secret like any other, or "" while it
// is unset. It reads the value set now, so a changed setting needs no restart.
func (s Settings) Get(key string) (string, error) {
	var v wire.Setting
	err := s.c.callCore("setting", wire.SettingRequest{Key: key}, &v)
	return v.Value, err
}

// Limit is an outside provider the plugin's manifest declares, whose request limits the core counts for all the
// plugin's calls on every server instance.
type Limit struct {
	c        *Call
	provider string
}

// Limit returns the provider's limit. Take one before every request to it.
func (c *Call) Limit(provider string) Limit { return Limit{c, provider} }

// Take counts one request to the provider and says ok while that is within its limits per minute and per day (a
// UTC day). Otherwise nothing is counted and retryAt is when the limit reached allows one again: a job returns
// NotReady until then, and a route says so.
func (l Limit) Take() (ok bool, retryAt time.Time, err error) {
	var t wire.Take
	if err := l.c.callCore("take", wire.TakeRequest{Provider: l.provider}, &t); err != nil {
		return false, time.Time{}, err
	}
	if t.RetryAt != nil {
		retryAt = *t.RetryAt
	}
	return t.OK, retryAt, nil
}

// callCore calls the core's method with body and decodes its answer into out: through the TestCore of Run, when the
// plugin was not served, and otherwise over gRPC.
func (c *Call) callCore(method string, body, out any) error {
	if test := c.plugin.test; test != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		v, err := test(c, method, b)
		if err != nil {
			return err
		}
		answer, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return json.Unmarshal(answer, out)
	}
	<-c.plugin.connected // at most go-plugin's 5 s, started at the latest by this call
	if c.plugin.coreErr != nil {
		return fmt.Errorf("the plugin could not connect to the core: %w", c.plugin.coreErr)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	in, err := json.Marshal(wire.CoreRequest{Token: c.token, Method: method, Body: b})
	if err != nil {
		return err
	}
	// Not cancelled with the call: the core decides whether the call is still running, and says so.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c), 10*time.Second)
	defer cancel()
	res, err := wire.Invoke(ctx, c.plugin.core, wire.CoreService, "Call", in)
	if err != nil {
		return errors.New(status.Convert(err).Message())
	}
	return json.Unmarshal(res, out)
}

// grpcPlugin is the plugin's side of go-plugin's plugin: it serves grodt.Plugin.
type grpcPlugin struct {
	plugin.Plugin // go-plugin's net/rpc half, never used
	p             *Plugin
}

func (g *grpcPlugin) GRPCServer(broker *plugin.GRPCBroker, s *grpc.Server) error {
	g.p.broker = broker
	wire.Register(s, wire.PluginService, map[string]wire.Method{"Call": g.p.call, "Health": g.p.health})
	return nil
}

func (g *grpcPlugin) GRPCClient(context.Context, *plugin.GRPCBroker, *grpc.ClientConn) (any, error) {
	return nil, errors.New("a plugin is not a client")
}
