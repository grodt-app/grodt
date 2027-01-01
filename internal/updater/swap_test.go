package updater

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	swapOldID        = "oldcontainer123456"
	swapNewID        = "newcontainer123456"
	swapRollbackID   = "rollbackcontainer123456"
	swapUpdaterID    = "updatercontainer123456"
	swapNewUpdaterID = "newupdatercontainer123456"
)

type recordedCreate struct {
	name string
	body map[string]any
}

// swapFake is a scripted fake Docker Engine: it records "METHOD path" of each call and the create bodies, and
// answers from the scenario its fields describe.
type swapFake struct {
	mu      sync.Mutex
	calls   []string
	creates []recordedCreate

	pullError string

	newRunning bool
	newExit    int
	newHealth  *string
	newLogs    string

	oldRunning bool
	oldExit    int
	oldHealth  *string

	rollbackCode       int
	restoreLogs        string
	updaterStartStatus int
	stopStatus         int
	createNewFails     bool
	startNewFails      bool
}

func newSwapFake() *swapFake {
	return &swapFake{
		newRunning:  true,
		newHealth:   strptr("healthy"),
		newLogs:     "new logs\n",
		oldRunning:  true,
		oldHealth:   strptr("healthy"),
		restoreLogs: "restore logs\n",
	}
}

func swapGrodtConfig() map[string]any {
	return map[string]any{
		"Image": "ghcr.io/grodt-app/grodt:0.17.0",
		"Env":   []any{"HOST=0.0.0.0", "ORIGINS=x"},
		"Labels": map[string]any{
			"traefik.enable": "true",
		},
		"Cmd":  []any{"serve"},
		"Tty":  false,
		"User": "grodt",
	}
}

func swapFull(id, name, image string, config map[string]any, running bool, exit int, health *string) map[string]any {
	state := map[string]any{"Running": running, "ExitCode": exit}
	if health != nil {
		state["Health"] = map[string]any{"Status": *health}
	}
	return map[string]any{
		"Id":     id,
		"Name":   name,
		"Image":  image,
		"Config": config,
		"HostConfig": map[string]any{
			"Binds":       []any{"grodt-data:/data"},
			"NetworkMode": "bridge",
		},
		"NetworkSettings": map[string]any{
			"Networks": map[string]any{
				"proxy": map[string]any{
					"Aliases":   []any{"oldcontainer", "grodt"},
					"IPAddress": "1.2.3.4",
				},
			},
		},
		"State": state,
	}
}

func (f *swapFake) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPost && path == "/images/create":
			if f.pullError != "" {
				_ = json.NewEncoder(w).Encode(map[string]string{"error": f.pullError})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]string{"status": "done"})
			}
		case r.Method == http.MethodGet && strings.HasPrefix(path, "/images/") && strings.HasSuffix(path, "/json"):
			switch {
			case strings.Contains(path, "sha256:oldimage"):
				_ = json.NewEncoder(w).Encode(map[string]any{"Id": "sha256:oldimage", "Config": map[string]any{
					"Env":    []any{"HOST=0.0.0.0", "PATH=/bin"},
					"Labels": map[string]any{"org.opencontainers.image.version": "v0.17.0"},
					"Cmd":    []any{"serve"},
				}})
			case strings.Contains(path, "sha256:updaterold"):
				_ = json.NewEncoder(w).Encode(map[string]any{"Id": "sha256:updaterold", "Config": map[string]any{
					"Env":    []any{"HOST=0.0.0.0", "PATH=/bin"},
					"Labels": map[string]any{"org.opencontainers.image.version": "v0.17.0"},
					"Cmd":    []any{"serve"},
				}})
			case strings.Contains(path, "grodt:0.18.1"):
				_ = json.NewEncoder(w).Encode(map[string]any{"Id": "sha256:newimage", "Config": map[string]any{
					"Labels": map[string]any{"org.opencontainers.image.version": "v0.18.1"},
				}})
			default:
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "no such image"})
			}
		case r.Method == http.MethodGet && strings.HasPrefix(path, "/containers/") && strings.HasSuffix(path, "/json"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/containers/"), "/json")
			switch id {
			case "grodt":
				_ = json.NewEncoder(w).Encode(swapFull(swapOldID, "/grodt", "sha256:oldimage", swapGrodtConfig(), true, 0, strptr("healthy")))
			case swapNewID:
				_ = json.NewEncoder(w).Encode(swapFull(swapNewID, "/grodt", "sha256:newimage", swapGrodtConfig(), f.newRunning, f.newExit, f.newHealth))
			case swapOldID:
				_ = json.NewEncoder(w).Encode(swapFull(swapOldID, "/grodt-previous", "sha256:oldimage", swapGrodtConfig(), f.oldRunning, f.oldExit, f.oldHealth))
			case "grodt-updater":
				_ = json.NewEncoder(w).Encode(swapFull(swapUpdaterID, "/grodt-updater", "sha256:updaterold", swapGrodtConfig(), true, 0, strptr("healthy")))
			default:
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "no such container"})
			}
		case r.Method == http.MethodPost && path == "/containers/create":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			name := r.URL.Query().Get("name")
			f.creates = append(f.creates, recordedCreate{name: name, body: body})
			if name == "grodt" && f.createNewFails {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "create failed"})
				return
			}
			id := "createdcontainer123456"
			switch name {
			case "grodt":
				id = swapNewID
			case "grodt-rollback":
				id = swapRollbackID
			case "grodt-updater":
				id = swapNewUpdaterID
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": id})
		case r.Method == http.MethodGet && strings.HasPrefix(path, "/containers/") && strings.HasSuffix(path, "/logs"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/containers/"), "/logs")
			switch id {
			case swapNewID:
				_, _ = w.Write(frame(1, f.newLogs))
			case swapRollbackID:
				_, _ = w.Write(frame(1, f.restoreLogs))
			default:
				_, _ = w.Write(frame(1, ""))
			}
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/wait"):
			_ = json.NewEncoder(w).Encode(map[string]int{"StatusCode": f.rollbackCode})
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/start"):
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/containers/"), "/start")
			if id == swapNewUpdaterID && f.updaterStartStatus != 0 {
				w.WriteHeader(f.updaterStartStatus)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "the new updater did not start"})
				return
			}
			if id == swapNewID && f.startNewFails {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "start failed"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/stop"):
			if f.stopStatus != 0 {
				w.WriteHeader(f.stopStatus)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "stop failed"})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

func swapEngine(t *testing.T, f *swapFake) *Engine {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(f.handler())
	srv.Listener = listener
	srv.Start()
	t.Cleanup(srv.Close)
	return NewEngine(socket)
}

func (f *swapFake) recordedCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *swapFake) recordedCreates() []recordedCreate {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedCreate(nil), f.creates...)
}

func swapperFor(engine *Engine) *DockerSwapper {
	return &DockerSwapper{
		Engine:        engine,
		Name:          "grodt",
		Self:          "grodt-updater",
		Now:           func() time.Time { return fakeNow },
		HealthTimeout: 200 * time.Millisecond,
		Poll:          10 * time.Millisecond,
	}
}

func assertCalls(t *testing.T, f *swapFake, want []string) {
	t.Helper()
	got := f.recordedCalls()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func runSwap(t *testing.T, f *swapFake) Result {
	t.Helper()
	engine := swapEngine(t, f)
	return swapperFor(engine).Swap(context.Background(), "0.18.1")
}

var swapPrefixCalls = []string{
	"GET /containers/grodt/json",
	"GET /images/sha256:oldimage/json",
	"POST /images/create",
	"GET /images/ghcr.io/grodt-app/grodt:0.18.1/json",
	"DELETE /containers/grodt-previous",
	"POST /containers/" + swapOldID + "/stop",
	"POST /containers/" + swapOldID + "/rename",
	"POST /containers/create",
	"POST /containers/" + swapNewID + "/start",
}

func TestSwapSuccess(t *testing.T) {
	f := newSwapFake()
	result := runSwap(t, f)
	if result.Outcome != Updated || result.From != "v0.17.0" || result.To != "0.18.1" || !result.At.Equal(fakeNow) {
		t.Errorf("result = %+v; want Updated from v0.17.0 to 0.18.1 at the fake now", result)
	}
	if result.Message != "Updated to v0.18.1." {
		t.Errorf("message = %q; want %q", result.Message, "Updated to v0.18.1.")
	}
	want := append(append([]string(nil), swapPrefixCalls...),
		"GET /containers/"+swapNewID+"/json",
		"DELETE /containers/grodt-previous")
	assertCalls(t, f, want)
	creates := f.recordedCreates()
	if len(creates) != 1 || creates[0].name != "grodt" {
		t.Fatalf("creates = %+v; want one create of grodt", creates)
	}
	if creates[0].body["Image"] != "ghcr.io/grodt-app/grodt:0.18.1" {
		t.Errorf("new container Image = %v; want ghcr.io/grodt-app/grodt:0.18.1", creates[0].body["Image"])
	}
	if env, _ := creates[0].body["Env"].([]any); len(env) != 1 || env[0] != "ORIGINS=x" {
		t.Errorf("new container Env = %v; want [ORIGINS=x]", creates[0].body["Env"])
	}
}

func TestSwapPullError(t *testing.T) {
	f := newSwapFake()
	f.pullError = "denied"
	result := runSwap(t, f)
	if result.Outcome != Failed {
		t.Errorf("outcome = %q; want failed (%+v)", result.Outcome, result)
	}
	want := "Could not download ghcr.io/grodt-app/grodt:0.18.1: denied."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	for _, call := range f.recordedCalls() {
		if strings.HasSuffix(call, "/stop") {
			t.Errorf("pull error stopped the old container: calls = %v", f.recordedCalls())
		}
	}
	assertCalls(t, f, []string{
		"GET /containers/grodt/json",
		"GET /images/sha256:oldimage/json",
		"POST /images/create",
	})
}

var swapRollbackCalls = []string{
	"GET /containers/" + swapNewID + "/json",
	"GET /containers/" + swapNewID + "/logs",
	"DELETE /containers/" + swapNewID,
	"DELETE /containers/grodt-rollback",
	"POST /containers/create",
	"POST /containers/" + swapRollbackID + "/start",
	"POST /containers/" + swapRollbackID + "/wait",
	"GET /containers/" + swapRollbackID + "/logs",
	"DELETE /containers/" + swapRollbackID,
}

func checkRollbackCreate(t *testing.T, f *swapFake) {
	t.Helper()
	creates := f.recordedCreates()
	if len(creates) != 2 {
		t.Fatalf("creates = %+v; want the new container and the rollback container", creates)
	}
	rollback := creates[1]
	if rollback.name != "grodt-rollback" {
		t.Fatalf("second create name = %q; want grodt-rollback", rollback.name)
	}
	if rollback.body["Image"] != "sha256:oldimage" {
		t.Errorf("rollback Image = %v; want the old image ID sha256:oldimage", rollback.body["Image"])
	}
	wantCmd := []any{"rollback", "v0.18.1", fakeNow.UTC().Format(time.RFC3339)}
	if !reflect.DeepEqual(rollback.body["Cmd"], wantCmd) {
		t.Errorf("rollback Cmd = %v; want %v", rollback.body["Cmd"], wantCmd)
	}
	if hostConfig, _ := rollback.body["HostConfig"].(map[string]any); hostConfig["NetworkMode"] != "none" {
		t.Errorf("rollback HostConfig = %v; want NetworkMode none", rollback.body["HostConfig"])
	} else if binds, _ := hostConfig["Binds"].([]any); len(binds) != 1 || binds[0] != "grodt-data:/data" {
		t.Errorf("rollback HostConfig Binds = %v; want copied from the old container", hostConfig["Binds"])
	}
}

func TestSwapNewVersionStoppedRollsBack(t *testing.T) {
	f := newSwapFake()
	f.newRunning = false
	f.newExit = 1
	f.newLogs = "boom\n"
	result := runSwap(t, f)
	if result.Outcome != RolledBack {
		t.Fatalf("outcome = %q; want rolled_back (%+v)", result.Outcome, result)
	}
	want := "The new version stopped (exit code 1). The update to v0.18.1 failed; Grodt is back on v0.17.0."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	if result.Logs != "boom\n" {
		t.Errorf("logs = %q; want %q", result.Logs, "boom\n")
	}
	checkRollbackCreate(t, f)
	wantCalls := append(append([]string(nil), swapPrefixCalls...), swapRollbackCalls...)
	wantCalls = append(wantCalls,
		"POST /containers/"+swapOldID+"/rename",
		"POST /containers/"+swapOldID+"/start",
		"GET /containers/"+swapOldID+"/json")
	assertCalls(t, f, wantCalls)
}

func TestSwapRestoreFailure(t *testing.T) {
	f := newSwapFake()
	f.newRunning = false
	f.newExit = 1
	f.newLogs = "boom\n"
	f.rollbackCode = 1
	f.restoreLogs = "restore boom\n"
	result := runSwap(t, f)
	if result.Outcome != Failed {
		t.Fatalf("outcome = %q; want failed (%+v)", result.Outcome, result)
	}
	want := "The new version stopped (exit code 1). The update to v0.18.1 failed, and restoring the backup taken before it failed too: see Updates in the run guide."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	wantLogs := "boom\n" + "\n--- restore ---\n" + "restore boom\n"
	if result.Logs != wantLogs {
		t.Errorf("logs = %q; want %q", result.Logs, wantLogs)
	}
	wantCalls := append(append([]string(nil), swapPrefixCalls...), swapRollbackCalls...)
	wantCalls = append(wantCalls, "POST /containers/"+swapOldID+"/rename")
	assertCalls(t, f, wantCalls)
	for _, call := range f.recordedCalls()[len(swapPrefixCalls)+len(swapRollbackCalls):] {
		if call == "POST /containers/"+swapOldID+"/start" {
			t.Errorf("old container was started after a failed restore: calls = %v", f.recordedCalls())
		}
	}
}

func TestSwapOldNotHealthyAfterRollback(t *testing.T) {
	f := newSwapFake()
	f.newRunning = false
	f.newExit = 1
	f.oldHealth = strptr("starting")
	result := runSwap(t, f)
	if result.Outcome != Failed {
		t.Fatalf("outcome = %q; want failed (%+v)", result.Outcome, result)
	}
	want := "The new version stopped (exit code 1). The update to v0.18.1 failed, and the previous version did not start again: see Updates in the run guide."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	found := false
	for _, call := range f.recordedCalls() {
		if call == "POST /containers/"+swapOldID+"/start" {
			found = true
		}
	}
	if !found {
		t.Errorf("old container was never started after the rollback: calls = %v", f.recordedCalls())
	}
}

func TestSwapHealthStartingUntilTimeout(t *testing.T) {
	f := newSwapFake()
	f.newHealth = strptr("starting")
	result := runSwap(t, f)
	if result.Outcome != RolledBack {
		t.Fatalf("outcome = %q; want rolled_back (%+v)", result.Outcome, result)
	}
	want := "The new version was not healthy in time. The update to v0.18.1 failed; Grodt is back on v0.17.0."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
}

func TestReplaceSelfSuccess(t *testing.T) {
	f := newSwapFake()
	engine := swapEngine(t, f)
	if err := swapperFor(engine).ReplaceSelf(context.Background(), "0.18.1"); err != nil {
		t.Fatalf("ReplaceSelf: %v", err)
	}
	assertCalls(t, f, []string{
		"GET /containers/grodt-updater/json",
		"GET /images/sha256:updaterold/json",
		"DELETE /containers/grodt-updater-previous",
		"POST /containers/" + swapUpdaterID + "/rename",
		"POST /containers/create",
		"POST /containers/" + swapNewUpdaterID + "/start",
	})
	creates := f.recordedCreates()
	if len(creates) != 1 || creates[0].name != "grodt-updater" {
		t.Fatalf("creates = %+v; want one create of grodt-updater", creates)
	}
	if creates[0].body["Image"] != "ghcr.io/grodt-app/grodt:0.18.1" {
		t.Errorf("new updater Image = %v; want ghcr.io/grodt-app/grodt:0.18.1", creates[0].body["Image"])
	}
}

func TestReplaceSelfFailureOnStart(t *testing.T) {
	f := newSwapFake()
	f.updaterStartStatus = http.StatusInternalServerError
	engine := swapEngine(t, f)
	err := swapperFor(engine).ReplaceSelf(context.Background(), "0.18.1")
	if err == nil {
		t.Fatal("ReplaceSelf = nil; want the start error")
	}
	assertCalls(t, f, []string{
		"GET /containers/grodt-updater/json",
		"GET /images/sha256:updaterold/json",
		"DELETE /containers/grodt-updater-previous",
		"POST /containers/" + swapUpdaterID + "/rename",
		"POST /containers/create",
		"POST /containers/" + swapNewUpdaterID + "/start",
		"DELETE /containers/" + swapNewUpdaterID,
		"POST /containers/" + swapUpdaterID + "/rename",
	})
}

func TestSwapStopOldFails(t *testing.T) {
	f := newSwapFake()
	f.stopStatus = http.StatusInternalServerError
	result := runSwap(t, f)
	if result.Outcome != Failed {
		t.Fatalf("outcome = %q; want failed (%+v)", result.Outcome, result)
	}
	want := "Could not stop the running Grodt: stop failed."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	if creates := f.recordedCreates(); len(creates) != 0 {
		t.Errorf("creates = %+v; want no create call", creates)
	}
	assertCalls(t, f, []string{
		"GET /containers/grodt/json",
		"GET /images/sha256:oldimage/json",
		"POST /images/create",
		"GET /images/ghcr.io/grodt-app/grodt:0.18.1/json",
		"DELETE /containers/grodt-previous",
		"POST /containers/" + swapOldID + "/stop",
		"POST /containers/" + swapOldID + "/rename",
		"POST /containers/" + swapOldID + "/start",
	})
}

func TestSwapCreateNewFailsRollsBack(t *testing.T) {
	f := newSwapFake()
	f.createNewFails = true
	result := runSwap(t, f)
	if result.Outcome != RolledBack {
		t.Fatalf("outcome = %q; want rolled_back (%+v)", result.Outcome, result)
	}
	want := "The new version did not start: create failed. The update to v0.18.1 failed; Grodt is back on v0.17.0."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	checkRollbackCreate(t, f)
	assertCalls(t, f, []string{
		"GET /containers/grodt/json",
		"GET /images/sha256:oldimage/json",
		"POST /images/create",
		"GET /images/ghcr.io/grodt-app/grodt:0.18.1/json",
		"DELETE /containers/grodt-previous",
		"POST /containers/" + swapOldID + "/stop",
		"POST /containers/" + swapOldID + "/rename",
		"POST /containers/create",
		"DELETE /containers/grodt-rollback",
		"POST /containers/create",
		"POST /containers/" + swapRollbackID + "/start",
		"POST /containers/" + swapRollbackID + "/wait",
		"GET /containers/" + swapRollbackID + "/logs",
		"DELETE /containers/" + swapRollbackID,
		"POST /containers/" + swapOldID + "/rename",
		"POST /containers/" + swapOldID + "/start",
		"GET /containers/" + swapOldID + "/json",
	})
}

func TestSwapStartNewFailsRollsBack(t *testing.T) {
	f := newSwapFake()
	f.startNewFails = true
	f.newLogs = "start boom\n"
	result := runSwap(t, f)
	if result.Outcome != RolledBack {
		t.Fatalf("outcome = %q; want rolled_back (%+v)", result.Outcome, result)
	}
	want := "The new version did not start: start failed. The update to v0.18.1 failed; Grodt is back on v0.17.0."
	if result.Message != want {
		t.Errorf("message = %q; want %q", result.Message, want)
	}
	if result.Logs != "start boom\n" {
		t.Errorf("logs = %q; want %q", result.Logs, "start boom\n")
	}
	checkRollbackCreate(t, f)
	wantCalls := append(append([]string(nil), swapPrefixCalls...),
		"GET /containers/"+swapNewID+"/logs",
		"DELETE /containers/"+swapNewID,
		"DELETE /containers/grodt-rollback",
		"POST /containers/create",
		"POST /containers/"+swapRollbackID+"/start",
		"POST /containers/"+swapRollbackID+"/wait",
		"GET /containers/"+swapRollbackID+"/logs",
		"DELETE /containers/"+swapRollbackID,
		"POST /containers/"+swapOldID+"/rename",
		"POST /containers/"+swapOldID+"/start",
		"GET /containers/"+swapOldID+"/json")
	assertCalls(t, f, wantCalls)
}
