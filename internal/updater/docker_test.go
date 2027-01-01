package updater

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// dockerFake is a fake Docker Engine on a Unix socket, for the Engine method tests.
type dockerFake struct {
	mu           sync.Mutex
	auth         string
	hasAuth      bool
	query        url.Values
	pullBody     string
	startStatus  int
	stopStatus   int
	removeStatus int
	waitCode     int
	logsBody     []byte
}

func (f *dockerFake) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/images/create":
			f.query = r.URL.Query()
			_, f.hasAuth = r.Header["X-Registry-Auth"]
			f.auth = r.Header.Get("X-Registry-Auth")
			body := f.pullBody
			if body == "" {
				body = "{\"status\":\"done\"}\n"
			}
			_, _ = w.Write([]byte(body))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			status := f.startStatus
			if status == 0 {
				status = http.StatusNoContent
			}
			w.WriteHeader(status)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
			status := f.stopStatus
			if status == 0 {
				status = http.StatusNoContent
			}
			w.WriteHeader(status)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/containers/"):
			status := f.removeStatus
			if status == 0 {
				status = http.StatusNoContent
			}
			w.WriteHeader(status)
			if status >= 400 {
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "no such container"})
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/wait"):
			_ = json.NewEncoder(w).Encode(map[string]int{"StatusCode": f.waitCode})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/logs"):
			_, _ = w.Write(f.logsBody)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "not here: " + r.URL.Path})
		}
	})
}

func dockerEngine(t *testing.T, f *dockerFake) *Engine {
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

func TestPullSendsRegistryAuth(t *testing.T) {
	f := &dockerFake{pullBody: "{\"status\":\"pulling\"}\n{\"status\":\"done\"}\n"}
	engine := dockerEngine(t, f)
	if err := engine.Pull(context.Background(), "ghcr.io/grodt-app/grodt", "0.18.1", "someone", "secret"); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.query.Get("fromImage") != "ghcr.io/grodt-app/grodt" || f.query.Get("tag") != "0.18.1" {
		t.Errorf("Pull query = %v; want fromImage ghcr.io/grodt-app/grodt and tag 0.18.1", f.query)
	}
	if !f.hasAuth {
		t.Fatal("Pull sent no X-Registry-Auth header")
	}
	decoded, err := base64.URLEncoding.DecodeString(f.auth)
	if err != nil {
		t.Fatalf("X-Registry-Auth is not base64 URL encoding: %v", err)
	}
	var auth map[string]string
	if err := json.Unmarshal(decoded, &auth); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"username": "someone", "password": "secret", "serveraddress": "ghcr.io"}
	if len(auth) != len(want) {
		t.Errorf("X-Registry-Auth decoded = %v; want %v", auth, want)
	}
	for k, v := range want {
		if auth[k] != v {
			t.Errorf("X-Registry-Auth %s = %q; want %q (all %v)", k, auth[k], v, auth)
		}
	}
}

func TestPullWithoutUserSendsNoAuth(t *testing.T) {
	f := &dockerFake{}
	engine := dockerEngine(t, f)
	if err := engine.Pull(context.Background(), "ghcr.io/grodt-app/grodt", "0.18.1", "", ""); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hasAuth {
		t.Errorf("Pull without a user sent X-Registry-Auth = %q; want none", f.auth)
	}
}

func TestPullErrorInStream(t *testing.T) {
	f := &dockerFake{pullBody: "{\"status\":\"pulling\"}\n{\"error\":\"denied\"}\n"}
	engine := dockerEngine(t, f)
	err := engine.Pull(context.Background(), "ghcr.io/grodt-app/grodt", "0.18.1", "", "")
	if err == nil || err.Error() != "denied" {
		t.Errorf("Pull error = %v; want \"denied\"", err)
	}
}

func TestStartStopTreat304AsSuccess(t *testing.T) {
	f := &dockerFake{startStatus: http.StatusNotModified, stopStatus: http.StatusNotModified}
	engine := dockerEngine(t, f)
	if err := engine.Start(context.Background(), "abc"); err != nil {
		t.Errorf("Start on 304: %v; want nil", err)
	}
	if err := engine.Stop(context.Background(), "abc", 30); err != nil {
		t.Errorf("Stop on 304: %v; want nil", err)
	}
}

func TestRemoveTreats404AsSuccess(t *testing.T) {
	f := &dockerFake{removeStatus: http.StatusNotFound}
	engine := dockerEngine(t, f)
	if err := engine.Remove(context.Background(), "gone"); err != nil {
		t.Errorf("Remove on 404: %v; want nil", err)
	}
}

func TestWaitReturnsCode(t *testing.T) {
	f := &dockerFake{waitCode: 7}
	engine := dockerEngine(t, f)
	code, err := engine.Wait(context.Background(), "abc")
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if code != 7 {
		t.Errorf("Wait code = %d; want 7", code)
	}
}

func frame(stream byte, payload string) []byte {
	b := make([]byte, 8)
	b[0] = stream
	binary.BigEndian.PutUint32(b[4:8], uint32(len(payload)))
	return append(b, payload...)
}

func TestLogsDemultiplexesAndPassesTTY(t *testing.T) {
	f := &dockerFake{logsBody: append(frame(1, "a\n"), frame(2, "b\n")...)}
	engine := dockerEngine(t, f)
	got, err := engine.Logs(context.Background(), "abc", false)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	if got != "a\nb\n" {
		t.Errorf("Logs demultiplexed = %q; want %q", got, "a\nb\n")
	}
	f.mu.Lock()
	f.logsBody = []byte("a\nb\n")
	f.mu.Unlock()
	got, err = engine.Logs(context.Background(), "abc", true)
	if err != nil {
		t.Fatalf("Logs tty: %v", err)
	}
	if got != "a\nb\n" {
		t.Errorf("Logs tty = %q; want %q passed through", got, "a\nb\n")
	}
}
