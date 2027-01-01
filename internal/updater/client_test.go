package updater

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunAndClient(t *testing.T) {
	docker, engine := fakeEngine(t, "v0.17.0", false)
	srv := registryServer(t, []string{"0.17.0", "0.18.0"}, 0, 0, "", false)
	defer srv.Close()

	dir := shortDir(t)
	result := Result{From: "v0.17.0", To: "0.18.0", At: fakeNow, Outcome: Updated, Message: "done", Logs: "pulled"}
	swapper := &fakeSwapper{result: result, onSwap: func() { docker.setRunning("v0.18.0") }}
	u := newUpdater(engine, Registry{BaseURL: srv.URL, HTTP: srv.Client()}, Store{Dir: dir}, swapper)

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- u.Run(ctx, dir, time.Hour) }()

	socket := filepath.Join(dir, SocketName)
	client := Client{Socket: socket}

	// Wait until the updater serves.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the socket never appeared")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if info, err := os.Stat(socket); err != nil {
		t.Fatalf("stat socket: %v", err)
	} else if got := info.Mode().Perm(); got != 0o666 {
		t.Errorf("socket mode = %o; want 0666", got)
	}

	bg := context.Background()
	st, err := client.Status(bg)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Running != "v0.17.0" {
		t.Errorf("Status Running = %q; want v0.17.0", st.Running)
	}

	st, err = client.Check(bg)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if st.Latest == nil || *st.Latest != "0.18.0" {
		t.Errorf("Check Latest = %v; want 0.18.0", st.Latest)
	}

	st, err = client.Update(bg)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !st.Updating {
		t.Errorf("Update Status Updating = false; want true (%+v)", st)
	}

	// A second update once the swap is done (the fake Docker now runs v0.18.0, so
	// there is no newer release) is refused.
	deadline = time.Now().Add(2 * time.Second)
	for {
		st, err = client.Status(bg)
		if err == nil && !st.Updating && st.Last != nil && *st.Last == result {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			<-runErr
			t.Fatalf("status after the update = %+v, %v; want Updating false and Last %+v", st, err, result)
		}
		time.Sleep(10 * time.Millisecond)
	}

	_, err = client.Update(bg)
	var refused *RefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("second Update error = %v; want a *RefusedError", err)
	}
	if refused.Message != "There is no newer release." || refused.Error() != refused.Message {
		t.Errorf("refusal = %q; want \"There is no newer release.\"", refused.Message)
	}

	cancel()
	if err := <-runErr; err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Errorf("socket after Run stopped: stat error = %v; want not exist", err)
	}
}

func TestClientMissingSocket(t *testing.T) {
	client := Client{Socket: filepath.Join(shortDir(t), SocketName)}
	_, err := client.Status(context.Background())
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("Status on a missing socket error = %v; want ErrUnavailable", err)
	}
}

func TestClientServiceUnavailable(t *testing.T) {
	dir := shortDir(t)
	socket := filepath.Join(dir, SocketName)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"message":"docker is gone"}`))
	}))
	srv.Listener = listener
	srv.Start()
	defer srv.Close()

	_, err = Client{Socket: socket}.Status(context.Background())
	if err == nil || err.Error() != "docker is gone" {
		t.Fatalf("Status error = %v; want \"docker is gone\"", err)
	}
	var refused *RefusedError
	if errors.As(err, &refused) {
		t.Errorf("a 503 came back as a *RefusedError (%v); want a plain error", refused)
	}
}
