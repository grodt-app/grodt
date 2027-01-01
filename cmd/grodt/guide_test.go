package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The run guide, docs/running.md, must name every environment variable the binary reads and every command it takes,
// so that a setting added to the code without the guide fails make test.
var (
	// A variable read by name: os.Getenv, os.LookupEnv, and this package's env and folder.
	readsVariable = regexp.MustCompile(`\b(?:Getenv|LookupEnv|env|folder)\("([A-Z][A-Z0-9_]*)"`)
	// A command of the command table: `{name: "serve",`.
	takesCommand = regexp.MustCompile(`(?m)^\t+\{name: "([a-z-]+)",`)
)

func TestTheRunGuideNamesEveryVariableAndCommand(t *testing.T) {
	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "running.md"))
	if err != nil {
		t.Fatal(err)
	}
	variables := map[string]string{} // variable → a file that reads it
	commands := map[string]bool{}
	// The binary's own code: this package and the core's packages. Not the SDK, whose variables are a plugin's, and not
	// internal/dbtest, which only tests import.
	for _, root := range []string{".", filepath.Join("..", "..", "internal")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "dbtest" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range readsVariable.FindAllStringSubmatch(string(src), -1) {
				variables[m[1]] = path
			}
			for _, m := range takesCommand.FindAllStringSubmatch(string(src), -1) {
				commands[m[1]] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Guards the patterns themselves: a reading the patterns stopped matching would pass silently.
	for _, v := range []string{"DATABASE_URL", "PORT", "BACKUP_DIR", "LOG_LEVEL"} {
		if variables[v] == "" {
			t.Errorf("found no read of %s: the pattern no longer matches how cmd/grodt reads variables", v)
		}
	}
	for _, c := range []string{"serve", "restore", "health"} {
		if !commands[c] {
			t.Errorf("found no command %s: the pattern no longer matches the command table", c)
		}
	}
	for v, path := range variables {
		if !strings.Contains(string(guide), "`"+v+"`") {
			t.Errorf("docs/running.md does not name `%s`, which %s reads", v, path)
		}
	}
	for c := range commands {
		if !strings.Contains(string(guide), "`grodt "+c) {
			t.Errorf("docs/running.md does not name the command `grodt %s`", c)
		}
	}
}
