package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// pickBackup returns the newest of names that is a backup taken before version's migration at or after since: a
// name grodt-backup-<YYYYMMDDTHHMMSSZ>-before-<version>.db.gz, or the same sealed with age (.db.gz.age).
func pickBackup(names []string, version string, since time.Time) (string, bool) {
	const layout = "20060102T150405Z"
	suffix := "-before-" + version + ".db.gz"
	best := ""
	var bestTime time.Time
	found := false
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, "grodt-backup-")
		if !ok {
			continue
		}
		stamp := ""
		if trimmed, ok := strings.CutSuffix(rest, suffix+".age"); ok {
			stamp = trimmed
		} else if trimmed, ok := strings.CutSuffix(rest, suffix); ok {
			stamp = trimmed
		} else {
			continue
		}
		at, err := time.Parse(layout, stamp)
		if err != nil || at.Before(since) {
			continue
		}
		if !found || at.After(bestTime) {
			best, bestTime, found = name, at, true
		}
	}
	return best, found
}

// rollback restores the backup taken before version migrated the data, when one was taken since the RFC 3339 time
// since. It is the updater's rollback step when an update fails.
func rollback(args []string) error {
	version, sinceText := args[0], args[1]
	since, err := time.Parse(time.RFC3339, sinceText)
	if err != nil {
		return err
	}
	folder := backupFolder()
	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	name, ok := pickBackup(names, version, since)
	if !ok {
		fmt.Printf("No backup was taken before %s since %s: nothing to restore.\n", version, sinceText)
		return nil
	}
	fmt.Printf("Restoring %s…\n", name)
	return restore([]string{"--replace", "--yes", filepath.Join(folder, name)})
}
