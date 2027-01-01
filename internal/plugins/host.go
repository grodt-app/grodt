package plugins

import (
	"context"
	"crypto/rand"
	"debug/elf"
	"debug/macho"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/grodt-app/grodt/sdk/wire"
)

var (
	// ErrNotRunning: the plugin has no running process here.
	ErrNotRunning = errors.New("the plugin is not running")
	// ErrNoHandler: the plugin does not have the handler it was called for.
	ErrNoHandler = errors.New("the plugin has no such handler")
)

// MaxAnswer is the most bytes the core reads of a plugin's answer to one call: a larger one fails the call, as the
// plugin's error.
const MaxAnswer = 16 << 20

// HandlerError is the error a plugin's handler answered a call with: its own message, which names no plugin.
type HandlerError struct{ Message string }

func (e HandlerError) Error() string { return e.Message }

// Host runs the processes of enabled plugins, one go-plugin child process per plugin, and is the
// core's side of their calls. It starts a plugin only when Sync wants it, so no code of a plugin runs before it is
// enabled.
//
// A wanted plugin is in one of three states: running (in procs), failed (in failed: it could not start, and is not
// tried again while it stays wanted), or restarting (in restarts: its process exited after it had started, and it
// starts again after a backoff). The pointers in procs and restarts tell a current process or restart from a stale
// one, so that an exit, a restart and a Sync cannot undo each other.
type Host struct {
	sync sync.Mutex // one Sync or restart at a time

	mu       sync.Mutex
	procs    map[string]*process // running, by plugin id
	failed   map[string]string   // why a wanted plugin could not start
	restarts map[string]*restart // wanted plugins whose process exited, until they start again
	calls    map[string]binding  // the running calls, by token
	revs     map[string]Wanted   // the revision and folder of each wanted plugin, as Sync was given them

	// methods are the SDK calls the core answers besides "owner", by name, such as "setting": set once, before the
	// first Sync.
	methods map[string]Method
}

// Caller is who made an SDK call: the plugin, the owner of its running call, nil for the whole installation, and
// SystemJob, whether that call is a system job's, the only calls that may write the plugin's shared storage.
type Caller struct {
	Plugin    string
	Owner     *uuid.UUID
	SystemJob bool
	// Handler is the handler of the core's call the SDK call is made in, such as "kinds/bond/value".
	Handler string
}

// Method answers an SDK call of c.Plugin, in one of its running calls for c.Owner (nil for the whole installation),
// with body, the call's JSON argument. Its result is sent back as JSON, and its error as the call's error.
type Method func(ctx context.Context, c Caller, body []byte) (any, error)

// restart is a plugin whose process exited, waiting to start again.
type restart struct {
	exits int           // in a row, each within 30 s of its start
	why   string        // how the process ended, such as "panic: …", or ""
	wait  time.Duration // from the exit to the next start
	timer *time.Timer
}

// binding is what a call's token binds the plugin's SDK calls to: the plugin, the owner the call is for (nil for the
// whole installation), whether it is a system job's call, and the handler it calls.
type binding struct {
	plugin    string
	owner     *uuid.UUID
	systemJob bool
	handler   string
}

// process is a plugin's running process.
type process struct {
	client  *plugin.Client
	conn    *grpc.ClientConn // to its grodt.Plugin
	core    uint32           // the broker id of the core's grodt.Core for it
	out     *output
	started time.Time
	sdk     string      // the SDK version its start-up health answer reported
	exits   int         // of the processes before it, in a row
	why     string      // how the last of them ended
	ended   atomic.Bool // a call found the process gone
}

// down says whether p is known to be gone, before the host has noticed its exit: a call found it gone, the core
// killed it, or it exited.
func (p *process) down() bool {
	return p.ended.Load() || p.out.killedFor() != "" || p.client.Exited()
}

// backoff counts the exit of a process that ran for up after exits before it in a row, and says how long the host
// waits before it starts the plugin again: 0.5 s for each exit in a row, at most 5 s. A process
// that ran for 30 s starts the count again.
func backoff(exits int, up time.Duration) (int, time.Duration) {
	if up >= 30*time.Second {
		exits = 0
	}
	exits++
	return exits, min(time.Duration(exits)*500*time.Millisecond, 5*time.Second)
}

// NewHost returns a host for the plugins Sync wants, which answers SDK calls with methods. It runs nothing until
// Sync.
func NewHost(methods map[string]Method) *Host {
	return &Host{procs: map[string]*process{}, failed: map[string]string{}, restarts: map[string]*restart{},
		calls: map[string]binding{}, revs: map[string]Wanted{}, methods: methods}
}

// Wanted is a plugin that Sync wants: Revision is its version and binaries' hash, as a change of either starts it
// again, Dir the absolute path of its own folder, in the plugin folder or the plugin cache, and PrivateNetwork whether
// its manifest lets it reach the local network, which the process gets in GRODT_PRIVATE_NETWORK.
type Wanted struct {
	Revision       string
	Dir            string
	PrivateNetwork bool
}

// Sync starts the plugins in want that are not running, stops those that are not in want, and starts again those
// whose revision or folder in want changed, such as an updated plugin's version and binaries' hash, or one moved from
// the plugin folder to the plugin cache. A plugin that could not start is not tried again while it stays
// in want with the same revision; one whose process exited, or was killed for hanging its health check, looping or
// losing its connection, is restarted by itself, with backoff.
func (h *Host) Sync(want map[string]Wanted) {
	h.sync.Lock()
	defer h.sync.Unlock()
	h.mu.Lock()
	var stop []*process
	for id, rev := range h.revs {
		if want[id] == rev {
			continue
		}
		if p := h.procs[id]; p != nil {
			stop = append(stop, p)
			delete(h.procs, id)
		}
		if r := h.restarts[id]; r != nil {
			r.timer.Stop()
			delete(h.restarts, id)
		}
		delete(h.failed, id)
		delete(h.revs, id)
	}
	var start []string
	for id, rev := range want {
		if _, ok := h.revs[id]; !ok {
			h.revs[id] = rev
			start = append(start, id)
		}
	}
	h.mu.Unlock()

	for _, p := range stop {
		p.client.Kill()
	}
	for _, id := range start {
		h.launch(id, want[id], 0, "")
	}
}

// Stop kills every running process and stops every restart timer, so that no plugin starts again: the server's
// shutdown, after which nothing syncs.
func (h *Host) Stop() {
	h.sync.Lock()
	defer h.sync.Unlock()
	h.mu.Lock()
	var stop []*process
	for id, p := range h.procs {
		stop = append(stop, p)
		delete(h.procs, id)
	}
	for id, r := range h.restarts {
		r.timer.Stop()
		delete(h.restarts, id)
	}
	h.mu.Unlock()
	for _, p := range stop {
		p.client.Kill()
	}
}

// launch starts the plugin id as w says, whose processes before exited exits times in a row, the last one as why says,
// and records it as running, or as failed.
func (h *Host) launch(id string, w Wanted, exits int, why string) {
	p, err := h.start(id, w.Dir, w.PrivateNetwork)
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.restarts, id)
	if err != nil {
		slog.Warn("a plugin could not start", "plugin", id, "err", err)
		h.failed[id] = err.Error()
		return
	}
	slog.Info("started a plugin", "plugin", id)
	p.exits, p.why = exits, why
	h.procs[id] = p
	go h.watch(id, p)
	go h.guard(id, p)
	go h.watchConnection(id, p)
}

// watch waits for the process p of the plugin id to exit, and then, unless the host stopped it, restarts it after
// a backoff. go-plugin tells of an exit only through Exited, so it is polled.
func (h *Host) watch(id string, p *process) {
	for !p.client.Exited() {
		time.Sleep(50 * time.Millisecond)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.procs[id] != p {
		return // stopped by Sync
	}
	delete(h.procs, id)
	go p.client.Kill() // cleans up go-plugin's side: its connection and socket folder
	r := &restart{why: p.out.why()}
	r.exits, r.wait = backoff(p.exits, time.Since(p.started))
	slog.Warn("a plugin's process exited; it is restarted", "plugin", id, "why", r.why, "in", r.wait)
	h.restarts[id] = r
	r.timer = time.AfterFunc(r.wait, func() {
		h.sync.Lock()
		defer h.sync.Unlock()
		h.mu.Lock()
		current := h.restarts[id] == r
		w := h.revs[id]
		h.mu.Unlock()
		if current { // not disabled meanwhile
			h.launch(id, w, r.exits, r.why)
		}
	})
}

// Status says whether the plugin id is "running" here, "restarting" after its process exited, or "failed", each
// with the last error, or "starting": wanted but not yet started, as on an instance that has not synced since
// another one enabled it.
func (h *Host) Status(id string) (status string, why *string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.procs[id]; p != nil {
		if p.exits == 0 {
			return "running", nil
		}
		return "running", new(exited(p.why) + " and was restarted")
	}
	if r := h.restarts[id]; r != nil {
		return "restarting", new(fmt.Sprintf("%s; restarting in %s", exited(r.why), r.wait))
	}
	if f := h.failed[id]; f != "" {
		return "failed", &f
	}
	return "starting", nil
}

// Running says whether the plugin id has a process here that is not known to be gone, so that a call reaches it.
func (h *Host) Running(id string) bool {
	h.mu.Lock()
	p := h.procs[id]
	h.mu.Unlock()
	return p != nil && !p.down()
}

// SDKVersion is the SDK version the plugin id's running process reported at its start-up health check, nil when it
// does not run or reported none.
func (h *Host) SDKVersion(id string) *string {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.procs[id]
	if p == nil || p.down() || p.sdk == "" {
		return nil
	}
	return &p.sdk
}

// exited says that a plugin's process exited, and how, when it is known.
func exited(why string) string {
	if why == "" {
		return "its process exited"
	}
	return "its process exited (" + why + ")"
}

// start starts the process of the plugin id from bin/<goos>-<goarch> in its folder dir, with only an allow-list of
// environment variables: go-plugin would pass the core's whole environment. privateNetwork is what
// the scan read of its manifest: whether it may reach the local network.
func (h *Host) start(id, dir string, privateNetwork bool) (*process, error) {
	folder, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	platform := runtime.GOOS + "-" + runtime.GOARCH
	bin := filepath.Join(folder, "bin", platform)
	if info, err := os.Stat(bin); err != nil || info.IsDir() {
		return nil, fmt.Errorf("no binary for this platform: expected bin/%s in the plugin's folder", platform)
	}
	// As the core's user: in the image that is not the user who unpacked the plugin, and an unpacked archive may have
	// lost the binary's modes.
	f, err := os.Open(bin)
	if err == nil {
		f.Close()
		_, err = exec.LookPath(bin)
	}
	if err != nil {
		return nil, fmt.Errorf("bin/%s cannot be read and run by the user Grodt runs as: make it readable and executable for everyone (chmod 755)", platform)
	}
	if err := checkBinary(bin, platform); err != nil {
		return nil, err
	}
	cmd := exec.Command(bin)
	cmd.Dir = folder
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir(), "HOME=" + folder,
		"GRODT_PLUGIN_ID=" + id, "GRODT_PLUGIN_DIR=" + folder}
	if privateNetwork {
		cmd.Env = append(cmd.Env, "GRODT_PRIVATE_NETWORK=1")
	}
	out := &output{id: id, cmd: cmd}
	logger := hclog.NewInterceptLogger(&hclog.LoggerOptions{Name: "plugin." + id, Level: hclog.Off, Output: io.Discard})
	logger.RegisterSink(out)
	client := plugin.NewClient(&plugin.ClientConfig{
		HandshakeConfig:  wire.Handshake,
		Plugins:          plugin.PluginSet{wire.Name: &corePlugin{host: h, id: id}},
		Cmd:              cmd,
		SkipHostEnv:      true,
		AllowedProtocols: []plugin.Protocol{plugin.ProtocolGRPC},
		StartTimeout:     10 * time.Second,
		Stderr:           out,
		Logger:           logger,
		// go-plugin dials with no limit; this later option wins (MaxAnswer).
		GRPCDialOptions: []grpc.DialOption{grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(MaxAnswer))},
	})
	p, err := dispense(client)
	if err != nil {
		client.Kill()
		// A plugin that wrote a handshake the core cannot use failed the handshake, whatever it printed as it died
		// after it (a binary that prints something else, then blocks, dies with Go's "deadlock" once killed). One that
		// exited before writing any handshake, as Serve does when it panics on a manifest it cannot serve, says why.
		if why := out.why(); why != "" && !spokeHandshake(err) {
			return nil, fmt.Errorf("the plugin exited as it started: %s", why)
		}
		return nil, handshakeError(err)
	}
	p.out, p.started = out, time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), healthTimeout)
	defer cancel()
	in, _ := json.Marshal(wire.HealthRequest{Core: p.core}) // the SDK dials the core's grodt.Core at once
	reply, err := wire.Invoke(ctx, p.conn, wire.PluginService, "Health", in)
	if err != nil {
		client.Kill()
		return nil, fmt.Errorf("the plugin does not answer: %s", status.Convert(err).Message())
	}
	var health wire.Health
	if json.Unmarshal(reply, &health) == nil { // a plugin that answers something else still runs; its SDK version is unknown
		p.sdk = health.SDK
	}
	return p, nil
}

// checkBinary refuses the file bin unless its executable header says it is for platform, such as "linux-arm64",
// without running it.
func checkBinary(bin, platform string) error {
	name := "bin/" + platform
	got := ""
	if f, err := elf.Open(bin); err == nil {
		goos := map[elf.OSABI]string{elf.ELFOSABI_NONE: "linux", elf.ELFOSABI_LINUX: "linux", elf.ELFOSABI_FREEBSD: "freebsd"}[f.OSABI]
		goarch := map[elf.Machine]string{elf.EM_X86_64: "amd64", elf.EM_AARCH64: "arm64", elf.EM_386: "386", elf.EM_ARM: "arm",
			elf.EM_RISCV: "riscv64"}[f.Machine]
		f.Close()
		if goos != "" && goarch != "" {
			got = goos + "-" + goarch
		}
	} else if f, err := macho.Open(bin); err == nil {
		if goarch := map[macho.Cpu]string{macho.CpuAmd64: "amd64", macho.CpuArm64: "arm64"}[f.Cpu]; goarch != "" {
			got = "darwin-" + goarch
		}
		f.Close()
	}
	switch got {
	case platform:
		return nil
	case "":
		return fmt.Errorf("%s is not a %s executable: ask the plugin's author for a %s build", name, platform, platform)
	default:
		return fmt.Errorf("%s is built for %s: ask the plugin's author for a %s build", name, got, platform)
	}
}

// spokeHandshake says whether err, go-plugin's failure to start a plugin, means the plugin wrote a handshake line
// go-plugin could not use: a line it did not recognise, or one of another plugin API version. A plugin that exited
// before writing anything also gets "unrecognized remote plugin message", but with nothing after it.
func spokeHandshake(err error) bool {
	msg, _, _ := strings.Cut(err.Error(), "\n")
	if strings.Contains(strings.ToLower(msg), "incompatible api version") {
		return true
	}
	_, line, ok := strings.Cut(msg, "nrecognized remote plugin message:")
	return ok && strings.TrimSpace(line) != ""
}

// handshakeError says why go-plugin could not start a plugin's process. Such a binary is not one this Grodt can run,
// so it is not tried again.
func handshakeError(err error) error {
	msg, _, _ := strings.Cut(err.Error(), "\n")
	if v, ok := strings.CutPrefix(msg, "incompatible API version with plugin. Plugin version: "); ok {
		v, _, _ = strings.Cut(v, ",")
		return fmt.Errorf("the plugin speaks plugin API %s, and this Grodt speaks %d: rebuild it against SDK v%[2]d", v, wire.APIVersion)
	}
	if msg != "" {
		msg = strings.ToLower(msg[:1]) + msg[1:]
	}
	return fmt.Errorf("the plugin failed the handshake (%s): rebuild it against SDK v%d", msg, wire.APIVersion)
}

// dispense starts client's process and returns it as a process.
func dispense(client *plugin.Client) (*process, error) {
	rpc, err := client.Client()
	if err != nil {
		return nil, err
	}
	raw, err := rpc.Dispense(wire.Name)
	if err != nil {
		return nil, err
	}
	p := raw.(*process)
	p.client = client
	return p, nil
}

// Call calls the handler of the plugin id, such as "routes/whoami", with the JSON body (nil for none), for owner
// (nil for the whole installation), and returns its JSON answer. It waits at most CallTimeout, or until ctx's deadline
// when it has one, as a job's call has its job's timeout. While it runs, the
// plugin's SDK calls with its token act for this plugin and owner; after it, they are refused. ErrNotRunning means
// the call was not sent: there was no process, or it was known to be gone, as once a call found it gone. So a crash
// fails the calls it was sent before it, and not those that follow it before the host notices the exit. ErrNoHandler
// means the plugin has no such handler, and HandlerError that the handler answered an error; any other error is the
// host's own, naming the plugin: it did not answer in time, or its process ended during the call.
func (h *Host) Call(ctx context.Context, id string, owner *uuid.UUID, handler string, body []byte) ([]byte, error) {
	return h.call(ctx, binding{plugin: id, owner: owner}, handler, body)
}

// CallSystemJob calls the handler of the system job key of the plugin id, jobs/<key>, as Call does for no owner,
// except that the plugin's SDK calls in it are a system job's (Caller.SystemJob), which may write its shared storage.
// Only the scheduler's run of a system job calls it.
func (h *Host) CallSystemJob(ctx context.Context, id, key string, body []byte) ([]byte, error) {
	return h.call(ctx, binding{plugin: id, systemJob: true}, "jobs/"+key, body)
}

// call is Call with the binding b of the plugin b.plugin's SDK calls during it.
func (h *Host) call(ctx context.Context, b binding, handler string, body []byte) ([]byte, error) {
	id := b.plugin
	token := rand.Text()
	b.handler = handler
	h.mu.Lock()
	p := h.procs[id]
	if p != nil && p.down() {
		p = nil
	}
	if p != nil {
		h.calls[token] = b
	}
	h.mu.Unlock()
	if p == nil {
		return nil, ErrNotRunning
	}
	defer func() {
		h.mu.Lock()
		delete(h.calls, token)
		h.mu.Unlock()
	}()
	in, err := json.Marshal(wire.CallRequest{Token: token, Core: p.core, Handler: handler, Body: body})
	if err != nil {
		return nil, err
	}
	timeout := CallTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = time.Until(deadline).Round(time.Second) // the caller's, such as a job's timeout
	} else {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, CallTimeout)
		defer cancel()
	}
	out, err := wire.Invoke(ctx, p.conn, wire.PluginService, "Call", in)
	switch status.Code(err) {
	case codes.OK:
		return out, nil
	case codes.NotFound:
		return nil, ErrNoHandler
	case codes.Unavailable:
		p.ended.Store(true)
		// A process still there is restarted, as p is never called again: an older SDK passed a handler's own error on
		// with its code. A second later, so that an exit or a dropped connection, which the host handles itself, keeps its why.
		time.AfterFunc(time.Second, func() { h.kill(id, p, "a call found it unreachable") })
		if why := p.out.killedFor(); why != "" {
			return nil, fmt.Errorf("%s was %s", id, why)
		}
		return nil, fmt.Errorf("%s's process ended during the call", id)
	case codes.DeadlineExceeded:
		slog.Warn("a plugin call timed out", "plugin", id, "handler", handler)
		return nil, fmt.Errorf("%s did not answer within %s", id, timeout)
	case codes.Canceled:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, HandlerError{status.Convert(err).Message()}
	default:
		return nil, HandlerError{status.Convert(err).Message()}
	}
}

// callback answers an SDK call of the plugin id (grodt.Core/Call): only with the token of one of its running calls.
func (h *Host) callback(ctx context.Context, id string, in []byte) ([]byte, error) {
	var req wire.CoreRequest
	if err := json.Unmarshal(in, &req); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	h.mu.Lock()
	b, ok := h.calls[req.Token]
	h.mu.Unlock()
	if !ok || b.plugin != id {
		return nil, status.Error(codes.PermissionDenied, "SDK call outside an active core call")
	}
	if req.Method == "owner" {
		var o wire.Owner
		if b.owner != nil {
			o.Owner = new(b.owner.String())
		}
		return json.Marshal(o)
	}
	m := h.methods[req.Method]
	if m == nil {
		return nil, status.Errorf(codes.Unimplemented, "the core has no SDK call %q", req.Method)
	}
	out, err := m(ctx, Caller{Plugin: id, Owner: b.owner, SystemJob: b.systemJob, Handler: b.handler}, req.Body)
	if err != nil {
		return nil, err
	}
	return json.Marshal(out)
}

// corePlugin is the core's side of go-plugin's plugin for the plugin id: it serves grodt.Core for it on the broker.
type corePlugin struct {
	plugin.Plugin // go-plugin's net/rpc half, never used
	host          *Host
	id            string
}

func (c *corePlugin) GRPCClient(_ context.Context, broker *plugin.GRPCBroker, conn *grpc.ClientConn) (any, error) {
	core := broker.NextId()
	go broker.AcceptAndServe(core, func(opts []grpc.ServerOption) *grpc.Server {
		s := grpc.NewServer(opts...)
		wire.Register(s, wire.CoreService, map[string]wire.Method{
			"Call": func(ctx context.Context, in []byte) ([]byte, error) { return c.host.callback(ctx, c.id, in) },
		})
		return s
	})
	return &process{conn: conn, core: core}, nil
}

func (c *corePlugin) GRPCServer(*plugin.GRPCBroker, *grpc.Server) error {
	return errors.New("the core is not a plugin")
}
