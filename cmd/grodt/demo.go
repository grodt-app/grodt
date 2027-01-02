package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	demodata "github.com/grodt-app/grodt/internal/demo"
)

// demo starts Grodt on a new temporary folder with a made-up household's data, removed when it stops.
func demo() error {
	dir, err := os.MkdirTemp("", "grodt-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for key, name := range map[string]string{
		"DATA_DIR": "data", "BACKUP_DIR": "backups", "PLUGIN_CACHE_DIR": "plugins",
	} {
		if err := os.Setenv(key, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	if err := func() error {
		release, err := lockData(dataFolder(), fmt.Sprintf("another Grodt is already running on this data (%s)", dataFolder()))
		if err != nil {
			return err
		}
		defer release()
		d, err := open()
		if err != nil {
			return err
		}
		defer d.Close()
		if err := migrateInto(d); err != nil {
			return err
		}
		clock, err := nowClock()
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(demodata.TimeZone)
		if err != nil {
			return err
		}
		return demodata.Seed(context.Background(), d, clock().In(loc).Format(time.DateOnly))
	}(); err != nil {
		return err
	}
	fmt.Println("Grodt demo: a made-up household's data, thrown away when this stops.")
	fmt.Println("Sign in as demo with the password demo-grodt.")
	return serve(true)
}
