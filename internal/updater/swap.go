package updater

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// DockerSwapper is the real Swapper: it pulls the new image, swaps the Grodt container for a new one from it,
// waits for its health, and rolls back (restoring the backup taken before the update) when the new version does not
// come up. It also replaces the updater itself after a successful update. Zero durations take their defaults.
type DockerSwapper struct {
	Engine        *Engine
	Registry      Registry
	Name          string // the Grodt container; "" means "grodt"
	Self          string // the updater's own container
	Now           func() time.Time
	HealthTimeout time.Duration
	Poll          time.Duration
	StopTimeout   time.Duration
}

func (s *DockerSwapper) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *DockerSwapper) containerName() string {
	if s.Name != "" {
		return s.Name
	}
	return "grodt"
}

func (s *DockerSwapper) selfName() string {
	if s.Self != "" {
		return s.Self
	}
	return s.containerName() + "-updater"
}

func (s *DockerSwapper) healthTimeout() time.Duration {
	if s.HealthTimeout > 0 {
		return s.HealthTimeout
	}
	return 60 * time.Second
}

func (s *DockerSwapper) pollInterval() time.Duration {
	if s.Poll > 0 {
		return s.Poll
	}
	return time.Second
}

func (s *DockerSwapper) stopDuration() time.Duration {
	if s.StopTimeout > 0 {
		return s.StopTimeout
	}
	return 30 * time.Second
}

// imageVersion returns config's org.opencontainers.image.version label, or "" when it has none.
func imageVersion(config map[string]any) string {
	labels, ok := stringMap(config["Labels"])
	if !ok {
		return ""
	}
	if v, ok := labels["org.opencontainers.image.version"].(string); ok {
		return v
	}
	return ""
}

func configString(config map[string]any, key string) string {
	if v, ok := config[key].(string); ok {
		return v
	}
	return ""
}

func registryHost(image string) string {
	host, _, _ := strings.Cut(image, "/")
	return host
}

// waitForHealth polls the container id until it is healthy, it stops or reports unhealthy, or the health timeout
// passes. A container with no health check is healthy once it has been running for 10 s, scaled down with the
// timeout in tests.
func (s *DockerSwapper) waitForHealth(ctx context.Context, id string) (bool, string) {
	timeout := s.healthTimeout()
	poll := s.pollInterval()
	noHealth := 10 * time.Second
	if half := timeout / 2; half < noHealth {
		noHealth = half
	}
	start := time.Now()
	deadline := start.Add(timeout)
	for {
		container, err := s.Engine.InspectFull(ctx, id)
		if err == nil {
			if !container.State.Running {
				return false, fmt.Sprintf("The new version stopped (exit code %d).", container.State.ExitCode)
			}
			if container.State.Health != nil {
				switch container.State.Health.Status {
				case "healthy":
					return true, ""
				case "unhealthy":
					return false, "The new version reported unhealthy."
				}
			} else if time.Since(start) >= noHealth {
				return true, ""
			}
		}
		if !time.Now().Before(deadline) {
			return false, "The new version was not healthy in time."
		}
		select {
		case <-time.After(poll):
		case <-ctx.Done():
			return false, "The new version was not healthy in time."
		}
	}
}

// Swap pulls to, replaces the Grodt container with it, and rolls back on failure, as the package's update flow
// describes.
func (s *DockerSwapper) Swap(ctx context.Context, to string) Result {
	result := Result{To: to, At: s.now()}
	name := s.containerName()

	old, err := s.Engine.InspectFull(ctx, name)
	if err != nil {
		result.Outcome = Failed
		result.Message = fmt.Sprintf("Could not inspect the running Grodt: %v.", err)
		return result
	}
	oldImage, err := s.Engine.ImageConfig(ctx, old.Image)
	if err != nil {
		result.Outcome = Failed
		result.Message = fmt.Sprintf("Could not inspect the running Grodt: %v.", err)
		return result
	}
	result.From = imageVersion(oldImage)
	repo := repository(configString(old.Config, "Image"))

	user, password, _ := s.Registry.Credentials(registryHost(repo))
	if err := s.Engine.Pull(ctx, repo, to, user, password); err != nil {
		result.Outcome = Failed
		result.Message = fmt.Sprintf("Could not download %s:%s: %v.", repo, to, err)
		return result
	}
	next := "v" + to
	if config, err := s.Engine.ImageConfig(ctx, repo+":"+to); err == nil {
		if v := imageVersion(config); v != "" {
			next = v
		}
	}

	stopErr := s.Engine.Remove(ctx, name+"-previous")
	if stopErr == nil {
		stopErr = s.Engine.Stop(ctx, old.ID, int(s.stopDuration().Seconds()))
	}
	if stopErr == nil {
		stopErr = s.Engine.Rename(ctx, old.ID, name+"-previous")
	}
	if stopErr != nil {
		_ = s.Engine.Rename(ctx, old.ID, name)
		_ = s.Engine.Start(ctx, old.ID)
		result.Outcome = Failed
		result.Message = fmt.Sprintf("Could not stop the running Grodt: %v.", stopErr)
		return result
	}

	id, err := s.Engine.Create(ctx, name, recreateBody(old, oldImage, repo+":"+to))
	reason := ""
	if err != nil {
		reason = fmt.Sprintf("The new version did not start: %v.", err)
	} else if err := s.Engine.Start(ctx, id); err != nil {
		reason = fmt.Sprintf("The new version did not start: %v.", err)
	}
	if reason == "" {
		if healthy, why := s.waitForHealth(ctx, id); healthy {
			_ = s.Engine.Remove(ctx, name+"-previous")
			result.Outcome = Updated
			result.Message = fmt.Sprintf("Updated to %s.", next)
			return result
		} else {
			reason = why
		}
	}
	return s.rollback(ctx, result, old, id, reason, next)
}

// rollback runs the old image's rollback command in a one-off container, which restores the backup taken before
// the update migrated the data, then puts the old container back. reason is why the new version failed.
func (s *DockerSwapper) rollback(ctx context.Context, result Result, old FullContainer, id, reason, next string) Result {
	name := s.containerName()
	tty := false
	if v, ok := old.Config["Tty"].(bool); ok {
		tty = v
	}
	logs := ""
	if id != "" {
		logs, _ = s.Engine.Logs(ctx, id, tty)
		_ = s.Engine.Remove(ctx, id)
	}

	_ = s.Engine.Remove(ctx, name+"-rollback")
	hostConfig := map[string]any{"NetworkMode": "none"}
	for _, key := range []string{"Binds", "Mounts", "Tmpfs", "ReadonlyRootfs"} {
		if v, ok := old.HostConfig[key]; ok {
			hostConfig[key] = v
		}
	}
	body := map[string]any{
		"Image":      old.Image,
		"Cmd":        []any{"rollback", next, result.At.UTC().Format(time.RFC3339)},
		"Env":        old.Config["Env"],
		"HostConfig": hostConfig,
	}
	if user, ok := old.Config["User"]; ok && user != nil {
		body["User"] = user
	}
	rid, err := s.Engine.Create(ctx, name+"-rollback", body)
	code := 0
	if err == nil {
		if err = s.Engine.Start(ctx, rid); err == nil {
			waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			code, err = s.Engine.Wait(waitCtx, rid)
			cancel()
		}
	}
	restoreLogs := ""
	if rid != "" {
		restoreLogs, _ = s.Engine.Logs(ctx, rid, false)
		_ = s.Engine.Remove(ctx, rid)
	}
	if err != nil || code != 0 {
		_ = s.Engine.Rename(ctx, old.ID, name)
		result.Outcome = Failed
		result.Message = fmt.Sprintf("%s The update to %s failed, and restoring the backup taken before it failed too: see Updates in the run guide.", reason, next)
		result.Logs = logs + "\n--- restore ---\n" + restoreLogs
		return result
	}

	_ = s.Engine.Rename(ctx, old.ID, name)
	_ = s.Engine.Start(ctx, old.ID)
	if healthy, _ := s.waitForHealth(ctx, old.ID); healthy {
		result.Outcome = RolledBack
		result.Message = fmt.Sprintf("%s The update to %s failed; Grodt is back on %s.", reason, next, result.From)
		result.Logs = logs
		return result
	}
	result.Outcome = Failed
	result.Message = fmt.Sprintf("%s The update to %s failed, and the previous version did not start again: see Updates in the run guide.", reason, next)
	result.Logs = logs
	return result
}

// ReplaceSelf replaces the updater's own container with the to image of its repository, so the new updater takes
// over. On any error after the rename, the new container is removed and the old one put back under its name.
func (s *DockerSwapper) ReplaceSelf(ctx context.Context, to string) error {
	self := s.selfName()
	me, err := s.Engine.InspectFull(ctx, self)
	if err != nil {
		return err
	}
	meImage, err := s.Engine.ImageConfig(ctx, me.Image)
	if err != nil {
		return err
	}
	if err := s.Engine.Remove(ctx, self+"-previous"); err != nil {
		return err
	}
	if err := s.Engine.Rename(ctx, me.ID, self+"-previous"); err != nil {
		return err
	}
	nid, err := s.Engine.Create(ctx, self, recreateBody(me, meImage, repository(configString(me.Config, "Image"))+":"+to))
	if err != nil {
		_ = s.Engine.Rename(ctx, me.ID, self)
		return err
	}
	if err := s.Engine.Start(ctx, nid); err != nil {
		_ = s.Engine.Remove(ctx, nid)
		_ = s.Engine.Rename(ctx, me.ID, self)
		return err
	}
	return nil
}
