package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/grodt-app/grodt/internal/updater"
)

// runUpdater runs the updater container: it serves the updater socket in UPDATER_DIR, checks the registry every
// 24 hours, and stops on SIGINT or SIGTERM.
func runUpdater(args []string) error {
	dir := env("UPDATER_DIR", "/updater")
	grodtName := env("GRODT_NAME", "grodt")
	updaterName := env("UPDATER_NAME", grodtName+"-updater")
	engine := updater.NewEngine(env("DOCKER_SOCKET", "/var/run/docker.sock"))
	registry := updater.Registry{BaseURL: env("GRODT_TEST_REGISTRY_URL", ""), ConfigFile: env("DOCKER_CONFIG_FILE", "/docker-config/config.json")}
	swapper := &updater.DockerSwapper{Engine: engine, Registry: registry, Name: grodtName, Self: updaterName}
	u := &updater.Updater{
		Engine:   engine,
		Registry: registry,
		Store:    updater.Store{Dir: dir},
		Swapper:  swapper,
		Replacer: swapper,
		Name:     grodtName,
		Self:     updaterName,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return u.Run(ctx, dir, 24*time.Hour)
}
