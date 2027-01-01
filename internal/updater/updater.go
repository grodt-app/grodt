package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Swapper performs an update: it pulls the tag to, swaps the Grodt container for it, rolls back on failure, and
// returns the Result with From, To, At, Outcome, Message and Logs filled.
type Swapper interface {
	Swap(ctx context.Context, to string) Result
}

// Replacer replaces the updater itself with the to image of its repository, after a successful update.
type Replacer interface {
	ReplaceSelf(ctx context.Context, to string) error
}

// Updater is the updater container's logic: its Status, the release Check, and the accepted Update.
type Updater struct {
	Engine   *Engine
	Registry Registry
	Store    Store
	Swapper  Swapper
	Replacer Replacer
	Name     string // the Grodt container; "" means "grodt"
	Self     string // the updater's own container
	Now      func() time.Time

	mu sync.Mutex
}

func (u *Updater) now() time.Time {
	if u.Now != nil {
		return u.Now()
	}
	return time.Now()
}

func (u *Updater) containerName() string {
	if u.Name != "" {
		return u.Name
	}
	return "grodt"
}

// Status loads the stored status, then fills Running and Compose from the live Grodt container. Latest is kept
// only when it is still newer than Running, so after an update it clears.
func (u *Updater) Status(ctx context.Context) (Status, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	st, _, err := u.live(ctx)
	return st, err
}

// live is Status plus the container it read, for Check's repository. It assumes u.mu is held.
func (u *Updater) live(ctx context.Context) (Status, Container, error) {
	if u.Engine == nil {
		return Status{}, Container{}, errors.New("no Docker engine")
	}
	st, err := u.Store.Load()
	if err != nil {
		return Status{}, Container{}, err
	}
	container, err := u.Engine.InspectContainer(ctx, u.containerName())
	if err != nil {
		return Status{}, Container{}, err
	}
	image, err := u.Engine.InspectImage(ctx, container.Image)
	if err != nil {
		return Status{}, Container{}, err
	}
	st.Running = image.Config.Labels["org.opencontainers.image.version"]
	_, st.Compose = container.Config.Labels["com.docker.compose.project"]
	if st.Latest != nil {
		running, okRunning := ParseVersion(st.Running)
		latest, okLatest := ParseVersion(*st.Latest)
		if !okRunning || !okLatest || !Newer(latest, running) {
			st.Latest = nil
		}
	}
	return st, container, nil
}

// repository strips any :tag or @digest from a container's configured image, leaving the repository (with a
// registry host's port, when it has one).
func repository(image string) string {
	repo := image
	if at := strings.Index(repo, "@"); at >= 0 {
		repo = repo[:at]
	}
	// A tag's colon follows the last slash; a registry host's port precedes the first slash.
	if slash := strings.LastIndex(repo, "/"); slash >= 0 {
		if colon := strings.Index(repo[slash+1:], ":"); colon >= 0 {
			repo = repo[:slash+1+colon]
		}
	} else if colon := strings.Index(repo, ":"); colon >= 0 {
		repo = repo[:colon]
	}
	return repo
}

// Check asks the registry for the newest stable release of Grodt's image repository, records when it checked and
// any error (keeping the previous Latest then), saves the status and returns it.
func (u *Updater) Check(ctx context.Context) (Status, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	st, container, err := u.live(ctx)
	if err != nil {
		return Status{}, err
	}
	running, ok := ParseVersion(st.Running)
	checkedAt := u.now()
	st.CheckedAt = &checkedAt
	if !ok {
		msg := fmt.Sprintf("This Grodt's version, %s, is not a release.", st.Running)
		st.CheckError = &msg
		st.Latest = nil
		if err := u.Store.Save(st); err != nil {
			return st, err
		}
		return st, nil
	}
	tag, err := u.Registry.NewestStable(ctx, repository(container.Config.Image))
	if err != nil {
		msg := err.Error()
		st.CheckError = &msg
		if err := u.Store.Save(st); err != nil {
			return st, err
		}
		return st, nil
	}
	st.CheckError = nil
	st.Latest = nil
	if tag != "" {
		if latest, ok := ParseVersion(tag); ok && Newer(latest, running) {
			st.Latest = &tag
		}
	}
	if err := u.Store.Save(st); err != nil {
		return st, err
	}
	return st, nil
}

// Update refuses, with a Refusal, when Grodt runs under Compose, when an update is already running, or when there
// is no newer release. Otherwise it marks the status Updating, saves it, starts the swap in the background, and
// returns the status with Updating true.
func (u *Updater) Update(ctx context.Context) (Status, *Refusal, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	st, _, err := u.live(ctx)
	if err != nil {
		return Status{}, nil, err
	}
	switch {
	case st.Compose:
		return st, &Refusal{Message: "Grodt runs with Docker Compose: update it with docker compose pull and docker compose up -d."}, nil
	case st.Updating:
		return st, &Refusal{Message: "An update is already running."}, nil
	case st.Latest == nil:
		return st, &Refusal{Message: "There is no newer release."}, nil
	}
	latest := *st.Latest
	st.Updating = true
	if err := u.Store.Save(st); err != nil {
		return Status{}, nil, err
	}
	swapper := u.Swapper
	replacer := u.Replacer
	go func() {
		var result Result
		if swapper != nil {
			result = swapper.Swap(context.Background(), latest)
		} else {
			result = Result{Outcome: Failed, Message: "Updating is not built yet."}
		}
		u.mu.Lock()
		// Record the attempt in the stored status. Status reads Docker on every call, so the stored Running
		// and Latest need no refresh here.
		fresh, loadErr := u.Store.Load()
		if loadErr != nil {
			slog.Warn("the updater cannot load its status after an update", "err", loadErr)
			fresh = st
		}
		resultCopy := result
		fresh.Last = &resultCopy
		fresh.Updating = false
		if err := u.Store.Save(fresh); err != nil {
			slog.Warn("the updater cannot save its status after an update", "err", err)
		}
		u.mu.Unlock()
		// Last is saved before ReplaceSelf is called: the successor may stop this process at any moment after
		// it starts.
		if result.Outcome == Updated && replacer != nil {
			if err := replacer.ReplaceSelf(context.Background(), latest); err != nil {
				slog.Warn("the updater could not replace itself after the update", "err", err)
				u.mu.Lock()
				defer u.mu.Unlock()
				loaded, loadErr := u.Store.Load()
				saved := fresh
				if loadErr == nil {
					saved = loaded
				}
				if saved.Last != nil {
					saved.Last.Message += fmt.Sprintf(" The updater stays on the previous version: %v.", err)
					if saveErr := u.Store.Save(saved); saveErr != nil {
						slog.Warn("the updater cannot save its status after replacing itself", "err", saveErr)
					}
				}
			}
		}
	}()
	out := st
	out.Updating = true
	return out, nil, nil
}

// clearStale turns a stored Updating, left by an updater that stopped mid-update, into a failed Last. It assumes
// u.mu is held.
func (u *Updater) clearStale() error {
	st, err := u.Store.Load()
	if err != nil {
		return err
	}
	if !st.Updating {
		return nil
	}
	at := u.now()
	st.Last = &Result{Outcome: Failed, Message: "The updater stopped during the update.", At: at}
	st.Updating = false
	return u.Store.Save(st)
}

// Handler serves GET /v1/status, POST /v1/check and POST /v1/update as JSON. Any other request is a 404. An
// error from Status or Check is a 503 with the error's text.
func (u *Updater) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		st, err := u.Status(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, Refusal{Message: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("/v1/check", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		st, err := u.Check(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, Refusal{Message: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("/v1/update", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		st, refusal, err := u.Update(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, Refusal{Message: err.Error()})
			return
		}
		if refusal != nil {
			writeJSON(w, http.StatusConflict, *refusal)
			return
		}
		writeJSON(w, http.StatusAccepted, st)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// Run serves Handler on dir/SocketName until ctx is done: it clears a stale Updating, removes a stale socket
// file, listens, makes the socket connectable by Grodt's user, checks at the start and every every, and removes
// the socket file on return.
func (u *Updater) Run(ctx context.Context, dir string, every time.Duration) error {
	if dir != "" {
		u.mu.Lock()
		u.Store.Dir = dir
		if err := u.clearStale(); err != nil {
			u.mu.Unlock()
			return err
		}
		u.mu.Unlock()
	}
	if u.Self != "" && u.Engine != nil {
		if err := u.Engine.Remove(ctx, u.Self+"-previous"); err != nil {
			slog.Warn("the updater could not remove its previous container", "err", err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	socket := filepath.Join(dir, SocketName)
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	defer os.Remove(socket)

	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o666); err != nil {
		listener.Close()
		return err
	}

	checkCtx, cancelChecks := context.WithCancel(ctx)
	defer cancelChecks()
	var checks sync.WaitGroup
	checks.Add(1)
	go func() {
		defer checks.Done()
		if _, err := u.Check(checkCtx); err != nil {
			slog.Warn("the updater's release check failed", "err", err)
		}
		if every <= 0 {
			return
		}
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-checkCtx.Done():
				return
			case <-ticker.C:
				if _, err := u.Check(checkCtx); err != nil {
					slog.Warn("the updater's release check failed", "err", err)
				}
			}
		}
	}()

	srv := &http.Server{Handler: u.Handler()}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()

	select {
	case err := <-served:
		cancelChecks()
		checks.Wait()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		_ = srv.Close()
		<-served
		cancelChecks()
		checks.Wait()
		return nil
	}
}
