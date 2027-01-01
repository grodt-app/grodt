package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/go-hclog"
	"google.golang.org/grpc/connectivity"

	"github.com/grodt-app/grodt/sdk/wire"
)

// The numbers of containment, all here. The loop watchdog's were measured on the Pi,
// loaded and with one CPU.
const (
	// CallTimeout is how long the core waits for a plugin to answer one call.
	CallTimeout = 10 * time.Second
	// healthEvery is how often the core asks each process for its health, and healthTimeout how long it waits for
	// the answer before it kills the process.
	healthEvery   = time.Second
	healthTimeout = 2 * time.Second
	// loopCPU is the share of one CPU above which a process whose every running call has timed out counts as busy,
	// and loopReplies the health replies in a row it must be busy in (about loopReplies × healthEvery) to be killed.
	loopCPU     = 0.5
	loopReplies = 2
)

// loopWatch is the loop watchdog of one process. Go cannot stop a goroutine, so a handler that
// loops after its call timed out is stopped by killing its process. A call that timed out but sits idle is left
// alone, and so is a busy process with a call that has not timed out: that call may still answer in time.
type loopWatch struct {
	cpu  time.Duration // in the last reply
	at   time.Time     // when it came
	busy int           // replies in a row
}

// looping takes the health reply h that came at now, and says whether the process loops: every call it runs has
// timed out, and it used more than loopCPU of a CPU since the reply before, for loopReplies replies in a row.
func (w *loopWatch) looping(h wire.Health, now time.Time) bool {
	share := 0.0
	if !w.at.IsZero() && now.After(w.at) {
		share = float64(h.CPU-w.cpu) / float64(now.Sub(w.at))
	}
	w.cpu, w.at = h.CPU, now
	if h.Calls > 0 && h.Abandoned == h.Calls && share > loopCPU {
		w.busy++
	} else {
		w.busy = 0
	}
	return w.busy >= loopReplies
}

// guard asks the process p of the plugin id for its health every healthEvery, and kills it when it does not answer
// within healthTimeout or loops, until it is no longer the plugin's process.
func (h *Host) guard(id string, p *process) {
	var w loopWatch
	tick := time.NewTicker(healthEvery)
	defer tick.Stop()
	for range tick.C {
		if !h.current(id, p) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), healthTimeout)
		out, err := wire.Invoke(ctx, p.conn, wire.PluginService, "Health", []byte("{}"))
		cancel()
		var health wire.Health
		if err == nil {
			err = json.Unmarshal(out, &health)
		}
		switch {
		case err != nil:
			h.kill(id, p, fmt.Sprintf("it did not answer its health check within %s", healthTimeout))
			return
		case w.looping(health, time.Now()):
			h.kill(id, p, "every call it ran had timed out, and it kept using the CPU")
			return
		}
	}
}

// watchConnection kills the process p of the plugin id as soon as its connection leaves READY: go-plugin's stream
// of the plugin's standard output and error ends for good when the connection drops, even if gRPC connects again,
// and the plugin then blocks on its next large write. A new process has fresh streams.
func (h *Host) watchConnection(id string, p *process) {
	for s := p.conn.GetState(); s == connectivity.Ready; s = p.conn.GetState() {
		p.conn.WaitForStateChange(context.Background(), s)
	}
	h.kill(id, p, "its connection to the core dropped")
}

// current says whether p is the running process of the plugin id.
func (h *Host) current(id string, p *process) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.procs[id] == p
}

// kill kills the process p of the plugin id at once, for why, unless it is no longer the plugin's process. Its exit
// restarts it with backoff, as any exit does.
func (h *Host) kill(id string, p *process, why string) {
	if h.current(id, p) && p.out.kill(why) {
		slog.Warn("killed a plugin's process", "plugin", id, "why", why)
	}
}

// output is what the core reads of a plugin's process besides its calls: its raw standard error, passed on by
// go-plugin one line per Write, and go-plugin's own log of it. It keeps how the process ended: the first line of the
// last panic or fatal error it wrote, or why the core killed it.
type output struct {
	id  string
	cmd *exec.Cmd

	mu     sync.Mutex
	panic  string
	killed string
}

func (o *output) Write(b []byte) (int, error) {
	if bytes.HasPrefix(b, []byte("panic: ")) || bytes.HasPrefix(b, []byte("fatal error: ")) {
		o.mu.Lock()
		o.panic = strings.ToValidUTF8(string(b[:min(len(b), 200)]), "")
		o.mu.Unlock()
	}
	if slog.Default().Enabled(context.Background(), slog.LevelDebug) {
		slog.Debug("a plugin wrote to standard error", "plugin", o.id, "line", strings.ToValidUTF8(string(b), "�"))
	}
	return len(b), nil
}

// Accept takes go-plugin's log, whose own output is off: its parser of the plugin's standard error panics, taking
// the core down, on a JSON line whose "@message" is not a string.
func (o *output) Accept(_ string, level hclog.Level, msg string, args ...any) {
	if msg == "error encountered while scanning stdout" {
		// go-plugin reads raw fd 1 with a 64 KB line limit and stops for good after a longer line, so the plugin
		// would block on its next write to it.
		o.kill("it wrote a line longer than 64 KB to its raw standard output")
	}
	if level >= hclog.Warn {
		slog.Warn("go-plugin: "+msg, append([]any{"plugin", o.id}, args...)...)
	} else {
		slog.Debug("go-plugin: "+msg, append([]any{"plugin", o.id}, args...)...)
	}
}

// kill kills the process for why, and says whether it was not killed before.
func (o *output) kill(why string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.killed != "" {
		return false
	}
	o.killed = "killed: " + why
	o.cmd.Process.Kill()
	return true
}

// why says how the process ended: a panic, which is how it ended even if the core killed it as it died, or why the
// core killed it, or "" when neither is known.
func (o *output) why() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.panic != "" {
		return o.panic
	}
	return o.killed
}

// killedFor says why the core killed the process, or "" if it did not.
func (o *output) killedFor() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.killed
}
