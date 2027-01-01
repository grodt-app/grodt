// Package acceptance holds black-box tests: they start the built grodt binary on a fresh database and talk to it
// only over HTTP. Run them with `make acceptance`; see README.md.
package acceptance

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/apitest"
)

func TestMain(m *testing.M) {
	code := 1
	// This machine's Docker VM has about 8 GB shared with other services, so Go's default, the CPU count, runs too
	// many servers and browsers at once: four at a time unless the command line says otherwise.
	flag.Parse()
	if f := flag.Lookup("test.parallel"); f != nil && !parallelFlagSet() {
		f.Value.Set("4")
	}
	// No test asks the real Frankfurter: the fx job of a server whose test starts no fake rate server (fx_test.go)
	// fails to connect, as a closed port refuses at once, and is retried after a minute.
	os.Setenv("GRODT_TEST_FX_URL", "http://127.0.0.1:9/")
	// The install loop's times are seconds, not the production minutes and half a minute, so that the plugin cache's
	// tests wait seconds too.
	os.Setenv("GRODT_TEST_FAST_INSTALLS", "1")
	if err := useImage(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	for _, dir := range []string{probeDir, wrapperDir} {
		if dir != "" {
			os.RemoveAll(dir)
		}
	}
	os.Exit(code)
}

// parallelFlagSet says whether the command line set how many tests run at once, so that TestMain leaves it as given.
func parallelFlagSet() bool {
	for _, arg := range os.Args[1:] {
		if arg == "-test.parallel" || strings.HasPrefix(arg, "-test.parallel=") ||
			arg == "-parallel" || strings.HasPrefix(arg, "-parallel=") {
			return true
		}
	}
	return false
}

// wrapperDir holds imageWrapper as the binary under test when GRODT_IMAGE names an image; removed by TestMain.
var wrapperDir string

// useImage makes GRODT_BIN imageWrapper when GRODT_IMAGE names an image, so that every test and browser spec runs the
// image where it would run the binary. It first removes the containers an earlier run left behind (killed before its
// cleanup ran): each carries the label grodt-acceptance with the pid of the run that started it, and only those whose
// run has ended are removed, so that two runs at once leave each other's alone.
func useImage() (err error) {
	if os.Getenv("GRODT_IMAGE") == "" {
		return nil
	}
	// The pids its plugins report are those of Docker's Linux host, which the cleanups would signal: on macOS they name
	// other processes. Run it on Linux, such as in the dev container.
	if runtime.GOOS != "linux" {
		return fmt.Errorf("GRODT_IMAGE runs only on Linux, where the pids its plugins report are this machine's: use the dev container (make shell)")
	}
	out, err := exec.Command("docker", "ps", "--all", "--filter", "label=grodt-acceptance",
		"--format", `{{.ID}} {{.Label "grodt-acceptance"}}`).Output()
	if err != nil {
		return fmt.Errorf("listing the containers of earlier runs: %w", err)
	}
	for _, line := range strings.Fields(strings.ReplaceAll(string(out), " ", "/")) {
		id, run, _ := strings.Cut(line, "/")
		if pid, err := strconv.Atoi(run); err == nil && syscall.Kill(pid, 0) == syscall.ESRCH {
			exec.Command("docker", "rm", "--force", id).Run()
		}
	}
	os.Setenv("GRODT_TEST_RUN", strconv.Itoa(os.Getpid()))
	if wrapperDir, err = os.MkdirTemp("", "grodt-image-"); err != nil {
		return err
	}
	bin := filepath.Join(wrapperDir, "grodt")
	if err := os.WriteFile(bin, []byte(imageWrapper), 0o755); err != nil {
		return err
	}
	return os.Setenv("GRODT_BIN", bin)
}

// imageWrapper stands in for the binary when GRODT_IMAGE names an image: it runs the image as the compose file does
// (its own user, read-only, /tmp a tmpfs), with the variables the tests set and the plugin folder mounted at the same
// path, as is the folder of the test jobs. The folders are the tests', so the image's user reads them as anyone's but
// cannot write them, but for the data folder (DATA_DIR), the plugin cache (PLUGIN_CACHE_DIR) and the backup folder
// (BACKUP_DIR), which are mounted read-write and which the tests make writable for everyone: the data folder and the
// cache at their own paths, as compose.yaml mounts /var/lib/grodt/plugins, and the backup folder at its own path too,
// or the folder that holds it while it is missing, so that a test can create it later. The folder the probe's backup
// destination stores in (PROBE_BACKUP_DIR, a variable of the tests only, which the image does not get) is mounted at
// its own path, read-write; the tests make it writable for everyone. The folder of every other file named as an
// argument, such as the backup grodt restore reads, is mounted read-only. Host networking keeps 127.0.0.1 shared, so
// that the tests reach the server there; the host's process namespace lets the tests see its plugin processes by the
// pids they report.
const imageWrapper = `#!/usr/bin/env bash
opts=(--rm --interactive --network host --pid host --read-only --tmpfs /tmp --label "grodt-acceptance=$GRODT_TEST_RUN")
[[ -n $GRODT_CONTAINER ]] && opts+=(--name "$GRODT_CONTAINER")
[[ -n $DATA_DIR ]] && opts+=(--volume "$DATA_DIR:$DATA_DIR")
[[ -n $PLUGINS_DIR ]] && opts+=(--volume "$PLUGINS_DIR:$PLUGINS_DIR")
[[ -n $PLUGIN_CACHE_DIR ]] && opts+=(--volume "$PLUGIN_CACHE_DIR:$PLUGIN_CACHE_DIR")
[[ -n $GRODT_TEST_JOBS ]] && opts+=(--volume "$GRODT_TEST_JOBS:$GRODT_TEST_JOBS")
[[ -n $PROBE_BACKUP_DIR ]] && opts+=(--volume "$PROBE_BACKUP_DIR:$PROBE_BACKUP_DIR")
if [[ -n $BACKUP_DIR && -d $BACKUP_DIR ]]; then opts+=(--volume "$BACKUP_DIR:$BACKUP_DIR")
elif [[ -n $BACKUP_DIR && -d $(dirname -- "$BACKUP_DIR") ]]; then opts+=(--volume "$(dirname -- "$BACKUP_DIR"):$(dirname -- "$BACKUP_DIR")"); fi
for a in "$@"; do
	d=$(dirname -- "$a")
	[[ $a == /* && -f $a && $d != "$BACKUP_DIR" && $d != "$PROBE_BACKUP_DIR" ]] && opts+=(--volume "$d:$d:ro")
done
for v in DATA_DIR HOST PORT ORIGINS TRUSTED_PROXIES LOG_LEVEL PLUGINS_DIR PLUGIN_CACHE_DIR BACKUP_DIR GRODT_TEST_SECRET GRODT_TEST_JOBS GRODT_TEST_FX_URL GRODT_TEST_NOW GRODT_TEST_GITHUB_URL GRODT_TEST_FAST_INSTALLS GRODT_TEST_MIGRATE_UP_TO; do [[ -v $v ]] && opts+=(--env "$v"); done
exec docker run "${opts[@]}" "$GRODT_IMAGE" "$@"
`

// inImage skips the test when the suite runs against the image, saying why.
func inImage(t testing.TB, why string) {
	t.Helper()
	if os.Getenv("GRODT_IMAGE") != "" {
		t.Skip("against the image: " + why)
	}
}

// asServerUser runs script with the folder dir in reach, as Grodt's user where the suite runs against the image: in
// the image Grodt runs as user 65532, so the files it writes into a folder belong to that user, and the test, as the
// host's, can neither change nor remove them. On the host it runs script as the test's own user, which owns them then.
func asServerUser(t testing.TB, dir, script string) {
	t.Helper()
	var cmd *exec.Cmd
	if os.Getenv("GRODT_IMAGE") != "" {
		cmd = exec.Command("docker", "run", "--rm", "--user", "65532:65532", "-v", dir+":"+dir,
			"alpine:3", "sh", "-c", script)
	} else {
		cmd = exec.Command("sh", "-c", script)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("as the server's user, %q: %v\n%s", script, err, out)
	}
}

// sharedDataFolders records the data folders already made writable for the server's user, so that a server started
// again on one adds no second cleanup.
var sharedDataFolders sync.Map

// shareDataFolder makes dir writable for everyone, so that the image's user writes the database there, and, against
// the image, makes what the server wrote writable before the test's folder goes: those files belong to that user, and
// this run's user cannot remove them. Only the files that user owns are changed: the rest are this run's, which can
// remove them already. It runs once per data folder.
func shareDataFolder(t testing.TB, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatalf("making the data folder writable: %v", err)
	}
	if _, seen := sharedDataFolders.LoadOrStore(dir, true); seen {
		return
	}
	if os.Getenv("GRODT_IMAGE") == "" {
		return
	}
	t.Cleanup(func() {
		asServerUser(t, dir, "find '"+dir+"' -mindepth 1 -user \"$(id -u)\" -exec chmod a+rwX {} +")
	})
}

// server is a running grodt binary, stopped when its test ends.
type server struct {
	URL       string // base URL, e.g. http://127.0.0.1:41234
	DataDir   string // the data folder; pass it to startServer again for a second server on the same data
	log       *syncBuffer
	cmd       *exec.Cmd
	exited    chan struct{}
	container string // its container's name, against the image
}

// How long startServer waits for a server to become healthy. Idle, a server is healthy within 0.15 s, or
// 0.3 s against the image; on a loaded machine it took up to 8 s, mostly starting the container and applying the
// migrations, each of which prints a line. So the wait has no fixed length: it goes on while the server prints
// something at least every startStall (the longest silence measured, from the start to the first line, was 6 s), and
// startCeiling in all, so that a hung server, silent or not, still fails the test.
const (
	startStall   = 10 * time.Second
	startCeiling = 60 * time.Second
)

// healthClient asks a starting server whether it is healthy; its timeout keeps the wait for one that accepts a
// request but never answers within its limits.
var healthClient = &http.Client{Timeout: 5 * time.Second}

// startServer runs `grodt serve` on the data folder dataDir (usually dbtest.New(t)) on a free port and waits until it
// is healthy. It kills the server when the test ends and, if the test failed, prints what the server logged.
//
// The server takes a free port itself (PORT=0), so that no other test run on this machine can take it in between, and
// names it in its line "listening", which it logs once it listens. startServer asks it for its health only then:
// in the dev container on a Mac, a connection to 127.0.0.1 on a port that nothing in the Linux VM listens on,
// but a Mac program does, such as LM Studio, reaches that program through OrbStack, and a health request sent before
// the server listened kept that connection open, so that every later one was LM Studio's 404 too.
func startServer(t testing.TB, dataDir string) *server {
	t.Helper()
	shareDataFolder(t, dataDir)
	cmd := exec.Command(binary(t), "serve")
	exited := make(chan struct{})
	s := &server{DataDir: dataDir, log: &syncBuffer{}, cmd: cmd, exited: exited}
	// Its own TMPDIR, which its plugins get too: go-plugin's sockets stay behind there when a process is killed.
	cmd.Env = append(os.Environ(), "DATA_DIR="+dataDir, "HOST=127.0.0.1", "PORT=0", "TMPDIR="+t.TempDir())
	cmd.Env = append(cmd.Env, envFor(t)...) // so that a test's HOST or PORT overrides
	// Its own backup folder, unless the test gave one (withBackupDir): a fresh install backs up at its first start.
	if getEnv(t, "BACKUP_DIR") == "" {
		cmd.Env = append(cmd.Env, "BACKUP_DIR="+backupFolder(t))
	}
	// Its own plugin cache, unless the test gave one: writable by everyone, so that the image's user writes it too.
	cacheDir := getEnv(t, "PLUGIN_CACHE_DIR")
	if cacheDir == "" {
		cacheDir = backupFolder(t)
		cmd.Env = append(cmd.Env, "PLUGIN_CACHE_DIR="+cacheDir)
	}
	if os.Getenv("GRODT_IMAGE") != "" {
		// The image unpacks plugins into the cache as its user, whose files this run's user cannot remove: let a
		// container as that user make what is inside writable before the test's folder goes. Registered before the
		// server starts, so that it runs after the server's own stop cleanup.
		t.Cleanup(func() {
			if err := cacheWritable(cacheDir); err != nil {
				t.Logf("making the plugin cache writable for the cleanup: %v", err)
			}
		})
	}
	if os.Getenv("GRODT_IMAGE") != "" {
		// Its run's pid, which no other running run has in the dev containers' shared process namespace, and its number.
		s.container = fmt.Sprintf("grodt-acceptance-%d-%d", os.Getpid(), serversStarted.Add(1))
		cmd.Env = append(cmd.Env, "GRODT_CONTAINER="+s.container)
	}
	cmd.Stdout, cmd.Stderr = s.log, s.log
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting grodt: %v", err)
	}
	go func() { cmd.Wait(); close(exited) }()
	t.Cleanup(func() {
		s.kill()
		if t.Failed() {
			t.Logf("server log (%s):\n%s", s.URL, s.output())
		}
	})

	start := time.Now()
	progress, printed := start, 0
	var unhealthy error // why the last health request did not find it healthy
	for ; ; time.Sleep(50 * time.Millisecond) {
		select {
		case <-exited:
			t.Fatalf("grodt serve exited before it was healthy")
		default:
		}
		// The server logs the line once it listens, after everything it printed before, such as the setup code.
		if m := listeningLine.FindStringSubmatch(s.output()); m != nil {
			s.URL = "http://" + m[1]
			if unhealthy = s.health(); unhealthy == nil {
				return s
			}
		}
		now := time.Now()
		if n := s.log.Len(); n > printed {
			progress, printed = now, n
		}
		switch {
		case now.Sub(progress) > startStall:
			t.Fatalf("grodt serve was not healthy after %v, and printed nothing in the last %v; last health request: %v",
				now.Sub(start).Round(time.Millisecond), startStall, unhealthy)
		case now.Sub(start) > startCeiling:
			t.Fatalf("grodt serve was not healthy within %v, though it kept printing; last health request: %v",
				startCeiling, unhealthy)
		}
	}
}

var listeningLine = regexp.MustCompile(`listening addr=(\S+)`)

// serversStarted numbers this run's servers, for their containers' names.
var serversStarted atomic.Int64

// health asks the server for GET /api/v1/health, and says why it is not healthy: the request's error, or the answer.
func (s *server) health() error {
	resp, err := healthClient.Get(s.URL + "/api/v1/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d %q", resp.StatusCode, body)
	}
	return nil
}

// kill kills the server with SIGKILL, as the operating system would, and waits until it has exited.
func (s *server) kill() {
	if s.container != "" { // killing docker run would leave its container running
		exec.Command("docker", "kill", s.container).Run()
	}
	s.cmd.Process.Kill()
	<-s.exited
}

// stop stops the server with SIGTERM, as a service manager or docker stop would, and waits until it has exited.
func (s *server) stop() {
	if s.container != "" {
		exec.Command("docker", "stop", s.container).Run()
	} else {
		s.cmd.Process.Signal(syscall.SIGTERM)
	}
	<-s.exited
}

// exitCode returns the server's exit status once it has exited, or -2 while it runs. A process ended by a signal
// answers -1.
func (s *server) exitCode() int {
	select {
	case <-s.exited:
		return s.cmd.ProcessState.ExitCode()
	default:
		return -2
	}
}

// output returns everything the server has printed so far.
func (s *server) output() string { return s.log.String() }

// setupCode returns the newest setup code the server has printed, or "" when it has printed none.
func (s *server) setupCode() string {
	m := setupCodeLine.FindAllStringSubmatch(s.output(), -1)
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1][1]
}

var setupCodeLine = regexp.MustCompile(`Setup code: (\S+)`)

// runGrodt runs `grodt <args>` on the data folder dataDir (or with no data folder, which is "" for a command that needs
// no data) and returns its combined output and its error (non-nil on a non-zero exit).
func runGrodt(t testing.TB, dataDir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(binary(t), args...)
	cmd.Env = append(os.Environ(), envFor(t)...)
	if dataDir != "" {
		shareDataFolder(t, dataDir)
		cmd.Env = append(cmd.Env, "DATA_DIR="+dataDir)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// runGrodtWithInput runs `grodt <args>` on the data folder dataDir (or with no data folder, which is "" for a command
// that needs no data) with input as its standard input, which is then not a terminal, and returns its standard output,
// its standard error and its error (non-nil on a non-zero exit).
func runGrodtWithInput(t testing.TB, dataDir, input string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(binary(t), args...)
	cmd.Env = append(os.Environ(), envFor(t)...)
	if dataDir != "" {
		shareDataFolder(t, dataDir)
		cmd.Env = append(cmd.Env, "DATA_DIR="+dataDir)
	}
	cmd.Stdin = strings.NewReader(input)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// binary is the grodt binary under test, built by `make acceptance` and named by GRODT_BIN.
func binary(t testing.TB) string {
	t.Helper()
	bin := os.Getenv("GRODT_BIN")
	if bin == "" {
		t.Fatal("GRODT_BIN is not set: run `make acceptance`, or build with `make build` and set GRODT_BIN to the absolute path of bin/grodt")
	}
	return bin
}

// client is the shared JSON HTTP client of apitest.
type client = apitest.Client

// syncBuffer is a bytes.Buffer the server's output can be written to while a test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// cacheWritable makes what is inside the plugin cache cacheDir writable by everyone. Against the image, its user unpacks
// plugins there, whose files this run's user cannot change; a container as that user changes their mode. Against the
// binary, this run's user owns them already.
func cacheWritable(cacheDir string) error {
	if os.Getenv("GRODT_IMAGE") == "" {
		return nil
	}
	out, err := exec.Command("docker", "run", "--rm", "--user", "65532:65532", "-v", cacheDir+":"+cacheDir, "alpine:3",
		"find", cacheDir, "-mindepth", "1", "-exec", "chmod", "a+rwX", "{}", "+").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}
