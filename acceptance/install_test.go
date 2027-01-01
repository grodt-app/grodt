package acceptance

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestTheImagePrintsTheInstallScript(t *testing.T) {
	t.Parallel()
	out, err := runGrodt(t, dbtest.New(t), "install")
	if err != nil {
		t.Fatalf("grodt install: %v\n%s", err, out)
	}
	if !strings.HasPrefix(out, "#!/bin/sh\n") {
		t.Errorf("grodt install does not start with a sh shebang: %q", out)
	}
	if !strings.Contains(out, "\nDEFAULT_IMAGE=ghcr.io/grodt-app/grodt ") || !regexp.MustCompile(`\nDEFAULT_VERSION=\S+ `).MatchString(out) ||
		!strings.Contains(out, "${GRODT_VERSION:-$DEFAULT_VERSION}") {
		t.Errorf("grodt install does not pin the image's version")
	}
	if strings.Contains(out, "@TAG@") {
		t.Errorf("grodt install leaves @TAG@ in the script")
	}
	for _, want := range []string{"\nDEFAULT_NAME=grodt ", "${GRODT_NAME:-$DEFAULT_NAME}", "\nDATA_DIR=/data\n", `-v "$name:$DATA_DIR"`} {
		if !strings.Contains(out, want) {
			t.Errorf("grodt install does not name the container's volume with %q", want)
		}
	}
	if strings.Contains(out, "compose") {
		t.Errorf("grodt install still prints a compose file")
	}
	if !strings.Contains(out, "\nDEFAULT_PORT=47638 ") {
		t.Errorf("grodt install does not publish on 47638 by default")
	}
	file := filepath.Join(t.TempDir(), "install.sh")
	if err := os.WriteFile(file, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	if cmdOut, err := exec.Command("sh", "-n", file).CombinedOutput(); err != nil {
		t.Fatalf("sh -n on the printed script: %v\n%s", err, cmdOut)
	}
}

func TestSetupCodePrintsANewCodeWhileNoUserExists(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	stdout, stderr, err := runGrodtWithInput(t, srv.DataDir, "", "setup-code")
	if err != nil {
		t.Fatalf("grodt setup-code: %v\n%s", err, stderr)
	}
	code := strings.TrimSpace(stdout)
	if code == "" || strings.Contains(code, "\n") {
		t.Fatalf("grodt setup-code printed %q, want one non-empty line", stdout)
	}

	c := apitest.NewClient(t, srv.URL)
	old := api.SetupRequest{SetupCode: srv.setupCode(), Username: "owner", Password: "owner-password-for-tests"}
	if status := c.Do("POST", "/api/v1/setup", old, nil); status == http.StatusCreated {
		t.Fatalf("POST /api/v1/setup with the server's older code = %d, want it refused", status)
	}
	fresh := api.SetupRequest{SetupCode: code, Username: "owner", Password: "owner-password-for-tests"}
	c.Want("POST", "/api/v1/setup", fresh, http.StatusCreated)

	stdout, stderr, err = runGrodtWithInput(t, srv.DataDir, "", "setup-code")
	if err != nil {
		t.Fatalf("grodt setup-code with a user: %v\n%s", err, stderr)
	}
	if out := strings.TrimSpace(stdout); out != "" {
		t.Errorf("grodt setup-code with a user printed %q, want nothing", out)
	}
}

func TestTheInstallScriptStartsGrodtAndPrintsBothAddresses(t *testing.T) {
	t.Parallel()
	imageRef := os.Getenv("GRODT_IMAGE")
	if imageRef == "" {
		t.Skip("only against the image: it runs the image")
	}
	i := strings.LastIndex(imageRef, ":")
	if i < 0 {
		t.Fatalf("GRODT_IMAGE %q names no tag", imageRef)
	}
	repository, tag := imageRef[:i], imageRef[i+1:]

	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	origin := fmt.Sprintf("http://127.0.0.1:%d", port)

	name := fmt.Sprintf("grodt-acceptance-install-%d", os.Getpid())
	t.Cleanup(func() {
		exec.Command("docker", "rm", "-f", name).Run()
		exec.Command("docker", "rm", "-f", name+"-updater").Run()
		exec.Command("docker", "volume", "rm", name).Run()
		exec.Command("docker", "volume", "rm", name+"-updater").Run()
	})
	dir := t.TempDir()
	base := append(os.Environ(),
		"GRODT_DIR="+dir,
		"GRODT_IMAGE="+repository,
		"GRODT_VERSION="+tag,
		"GRODT_NAME="+name,
	)
	env := append(base[:len(base):len(base)], "GRODT_PORT="+fmt.Sprint(port))
	// tryScript runs the install script as the image prints it, by sh with the test's own settings and args.
	tryScript := func(env []string, args ...string) (string, error) {
		t.Helper()
		script, err := exec.Command("docker", "run", "--rm", imageRef, "install").CombinedOutput()
		if err != nil {
			t.Fatalf("docker run --rm %s install: %v\n%s", imageRef, err, script)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", append([]string{"-s", "--"}, args...)...)
		cmd.Dir = dir
		cmd.Env = env
		cmd.Stdin = strings.NewReader(string(script))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	// runScript runs the install script as tryScript does, and fails the test when it fails.
	runScript := func(env []string, args ...string) string {
		t.Helper()
		out, err := tryScript(env, args...)
		if err != nil {
			t.Fatalf("the install script: %v\n%s", err, out)
		}
		return out
	}
	// post sends body as JSON to path on the installed Grodt and returns the status code.
	installed := &apitest.Client{T: t, Base: origin, HTTP: http.DefaultClient}
	post := func(path string, body any) int {
		t.Helper()
		status, _, _, err := installed.Send("POST", path, body)
		if err != nil {
			t.Fatal(err)
		}
		return status
	}
	// setupNeeded asks the Grodt at base whether it still needs its first user.
	setupNeeded := func(base string) bool {
		t.Helper()
		resp, err := http.Get(base + "/api/v1/setup")
		if err != nil {
			t.Fatalf("GET %s/api/v1/setup: %v", base, err)
		}
		defer resp.Body.Close()
		var status api.SetupStatus
		if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
			t.Fatal(err)
		}
		return status.Needed
	}
	both := regexp.MustCompile(`Open http://127\.0\.0\.1:(\d+)(/setup#\S+)? on this machine, or http://([^\s/:]+):(\d+)(/setup#\S+)? from another machine on the network`)

	type containerMount struct {
		Name        string `json:"Name"`
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
	}
	type containerInspect struct {
		Config struct {
			Cmd []string `json:"Cmd"`
			Env []string `json:"Env"`
		} `json:"Config"`
		Mounts []containerMount `json:"Mounts"`
	}
	// inspectContainer inspects a container by name, decoding only the fields the checks below need.
	inspectContainer := func(container string) containerInspect {
		t.Helper()
		out, err := exec.Command("docker", "container", "inspect", "--format", "{{json .}}", container).Output()
		if err != nil {
			t.Fatalf("docker inspect %s: %v", container, err)
		}
		var got containerInspect
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatalf("docker inspect %s: %v\n%s", container, err, out)
		}
		return got
	}
	mountAt := func(c containerInspect, destination string) (containerMount, bool) {
		for _, m := range c.Mounts {
			if m.Destination == destination {
				return m, true
			}
		}
		return containerMount{}, false
	}
	isVolumeMount := func(m containerMount, volume string) bool {
		return m.Name == volume || m.Source == volume || strings.HasSuffix(m.Source, "/"+volume+"/_data")
	}

	out := runScript(env)
	if !strings.Contains(out, "Grodt is running in the container "+name+", with its data in the volume "+name+".") {
		t.Errorf("the install script does not name the container and its volume:\n%s", out)
	}
	// Its steps, without Docker's own output: the pull here fails, as the image is only on this machine.
	for _, want := range []string{"Pulling " + imageRef + "...\n", "Setting up the container " + name + "...\n", "Waiting for Grodt to start...\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("the install script does not print the step %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Error response from daemon") {
		t.Errorf("the install script prints Docker's own output without --verbose:\n%s", out)
	}
	m := both.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("the install script does not print the address on this machine and on the network:\n%s", out)
	}
	if m[1] != fmt.Sprint(port) || m[4] != fmt.Sprint(port) {
		t.Errorf("the printed ports are %s and %s, want %d for both:\n%s", m[1], m[4], port, out)
	}
	if m[2] == "" || m[2] != m[5] {
		t.Fatalf("the printed setup paths are %q and %q, want the same setup code in both:\n%s", m[2], m[5], out)
	}
	if m[3] == "127.0.0.1" || m[3] == "localhost" {
		t.Errorf("the network address is %s, want this machine's address on its network", m[3])
	}
	if !strings.Contains(out, "to create the first user.") {
		t.Errorf("the install script does not say the setup address creates the first user:\n%s", out)
	}
	// It writes no file, so its settings folder is still empty.
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("GRODT_DIR holds %d entries (%v), want none", len(entries), err)
	}
	// The updater container runs the image's updater command, alone holds the Docker socket, shares the updater volume with Grodt, and knows Grodt's name.
	updaterName := name + "-updater"
	updater := inspectContainer(updaterName)
	if len(updater.Config.Cmd) != 1 || updater.Config.Cmd[0] != "updater" {
		t.Errorf("the updater container's command is %v, want [updater]", updater.Config.Cmd)
	}
	if sock, ok := mountAt(updater, "/var/run/docker.sock"); !ok || sock.Source != "/var/run/docker.sock" {
		t.Errorf("the updater container does not mount /var/run/docker.sock: %v", updater.Mounts)
	}
	if vol, ok := mountAt(updater, "/updater"); !ok || !isVolumeMount(vol, updaterName) {
		t.Errorf("the updater container does not mount the volume %s at /updater: %v", updaterName, updater.Mounts)
	}
	hasGrodtName := false
	for _, e := range updater.Config.Env {
		if e == "GRODT_NAME="+name {
			hasGrodtName = true
		}
	}
	if !hasGrodtName {
		t.Errorf("the updater container's environment %v has no GRODT_NAME=%s", updater.Config.Env, name)
	}
	if vol, ok := mountAt(inspectContainer(name), "/updater"); !ok || !isVolumeMount(vol, updaterName) {
		t.Errorf("the Grodt container does not mount the volume %s at /updater", updaterName)
	}
	if !strings.Contains(out, "The updater runs in the container "+updaterName) {
		t.Errorf("the install script does not name the updater container:\n%s", out)
	}
	network := fmt.Sprintf("http://%s:%d", m[3], port)
	for _, base := range []string{origin, network} {
		if !setupNeeded(base) {
			t.Errorf("GET %s/api/v1/setup answers needed=false, want true", base)
		}
	}
	code := strings.TrimPrefix(m[2], "/setup#")
	if status := post("/api/v1/setup", api.SetupRequest{SetupCode: code, Username: "owner", Password: "owner-password-for-tests"}); status != http.StatusCreated {
		t.Errorf("POST /api/v1/setup with the printed code = %d, want 201", status)
	}

	// Again with a user, and --verbose: it keeps the data and the port, prints both addresses alone, and Docker's own
	// output, such as the new container's id.
	out = runScript(env, "--verbose")
	if !regexp.MustCompile(`(?m)^[0-9a-f]{64}$`).MatchString(out) {
		t.Errorf("the install script with --verbose does not print Docker's output, the container's id:\n%s", out)
	}
	if !strings.Contains(out, "Grodt is running in the container "+name+", with its data in the volume "+name+".") {
		t.Errorf("the second run does not name the container and its volume:\n%s", out)
	}
	if m := both.FindStringSubmatch(out); m == nil || m[1] != fmt.Sprint(port) || m[4] != fmt.Sprint(port) {
		t.Errorf("the second run does not print both addresses on port %d:\n%s", port, out)
	}
	if strings.Contains(out, "/setup#") {
		t.Errorf("the install script prints a setup address with a user already:\n%s", out)
	}
	if status := post("/api/v1/session", api.LoginRequest{Username: "owner", Password: "owner-password-for-tests"}); status != http.StatusCreated {
		t.Errorf("logging in after the second run = %d, want 201: the data was lost", status)
	}

	// published returns the first address the container is published on.
	published := func() string {
		t.Helper()
		out, err := exec.Command("docker", "port", name, "8080/tcp").Output()
		if err != nil {
			t.Fatalf("docker port %s 8080/tcp: %v", name, err)
		}
		got, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		return got
	}

	// Once more without GRODT_PORT: it keeps the port it was published on, on every interface.
	runScript(base)
	if got, want := published(), fmt.Sprintf("0.0.0.0:%d", port); got != want {
		t.Errorf("after a run without GRODT_PORT the container is published on %q, want %q", got, want)
	}

	// Published on this machine only, as for a proxy: it prints that address alone, and how to reach it from the network.
	out = runScript(append(base[:len(base):len(base)], fmt.Sprintf("GRODT_PORT=127.0.0.1:%d", port)))
	if !strings.Contains(out, "Open "+origin+".") {
		t.Errorf("the run published on 127.0.0.1 does not print its address:\n%s", out)
	}
	if strings.Contains(out, "from another machine") {
		t.Errorf("the run published on 127.0.0.1 prints a network address:\n%s", out)
	}
	if !strings.Contains(out, fmt.Sprintf("run this again with GRODT_PORT=%d to reach it from the network", port)) {
		t.Errorf("the run published on 127.0.0.1 does not say how to reach it from the network:\n%s", out)
	}

	// Without GRODT_PORT again, with the container stopped: it keeps the loopback address, and does not publish on the
	// network.
	if out, err := exec.Command("docker", "stop", name).CombinedOutput(); err != nil {
		t.Fatalf("docker stop %s: %v\n%s", name, err, out)
	}
	runScript(base)
	if got, want := published(), fmt.Sprintf("127.0.0.1:%d", port); got != want {
		t.Errorf("after a run without GRODT_PORT the container is published on %q, want %q", got, want)
	}

	// With the container removed and its volume kept, a volume of the container's name: it installs again on that
	// volume, and does not take the volume for the container.
	if out, err := exec.Command("docker", "rm", "-f", name).CombinedOutput(); err != nil {
		t.Fatalf("docker rm -f %s: %v\n%s", name, err, out)
	}
	runScript(env)
	if status := post("/api/v1/session", api.LoginRequest{Username: "owner", Password: "owner-password-for-tests"}); status != http.StatusCreated {
		t.Errorf("logging in after a run on the kept volume = %d, want 201: the data was lost", status)
	}

	// A failing step: it says which, with Docker's message, and fails.
	missing := repository + ":no-such-tag"
	out, err = tryScript(append(env[:len(env):len(env)], "GRODT_VERSION=no-such-tag"))
	if err == nil {
		t.Errorf("the install script with an image that does not exist succeeded:\n%s", out)
	}
	if !strings.Contains(out, "Could not pull "+missing+".\n") || !strings.Contains(out, "Error response from daemon") {
		t.Errorf("the install script does not say the pull failed, with Docker's message:\n%s", out)
	}

	// With GRODT_UPDATER=off, last so it leaves no updater behind: no updater container, no /updater mount on Grodt, and it says the updater is off.
	offOut := runScript(append(env[:len(env):len(env)], "GRODT_UPDATER=off"))
	if !strings.Contains(offOut, "The updater is off") {
		t.Errorf("the install script with GRODT_UPDATER=off does not say the updater is off:\n%s", offOut)
	}
	if err := exec.Command("docker", "container", "inspect", updaterName).Run(); err == nil {
		t.Errorf("the container %s exists after a run with GRODT_UPDATER=off, want none", updaterName)
	}
	if _, ok := mountAt(inspectContainer(name), "/updater"); ok {
		t.Errorf("the Grodt container mounts /updater after a run with GRODT_UPDATER=off, want no mount")
	}
}
