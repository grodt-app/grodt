package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/grodt-app/grodt/sdk"
)

// backupDestination serves the backup destination id: it stores each file under its name in the folder its
// setting backupDir names, and lists every regular file there, Grodt's or not. A file destination-<id> in the plugin's
// folder dir switches it: each word in it is a step that fails ("put", "list", "get", "delete"), and "corrupt" makes
// get give back other bytes than it took.
func backupDestination(dir, id string) sdk.BackupDestination {
	folder := func(c *sdk.Call) (string, error) {
		d, err := c.Settings().Get("backupDir")
		if err == nil && d == "" {
			err = errors.New("no folder is set")
		}
		return d, err
	}
	switched := func(step string) bool {
		b, _ := os.ReadFile(filepath.Join(dir, "destination-"+id))
		return slices.Contains(strings.Fields(string(b)), step)
	}
	fail := func(step string) error { return fmt.Errorf("the probe's %s is switched to fail", step) }
	return sdk.BackupDestination{
		Put: func(c *sdk.Call, name, path string) error {
			if switched("put") {
				return fail("put")
			}
			d, err := folder(c)
			if err != nil {
				return err
			}
			return copyFile(path, filepath.Join(d, name))
		},
		List: func(c *sdk.Call) ([]sdk.BackupFile, error) {
			if switched("list") {
				return nil, fail("list")
			}
			d, err := folder(c)
			if err != nil {
				return nil, err
			}
			entries, err := os.ReadDir(d)
			if err != nil {
				return nil, err
			}
			var files []sdk.BackupFile
			for _, e := range entries {
				if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
					files = append(files, sdk.BackupFile{Name: e.Name(), Size: info.Size(), Time: info.ModTime()})
				}
			}
			return files, nil
		},
		Get: func(c *sdk.Call, name, path string) error {
			if switched("get") {
				return fail("get")
			}
			if switched("corrupt") {
				return os.WriteFile(path, []byte("not what it took"), 0o600)
			}
			d, err := folder(c)
			if err != nil {
				return err
			}
			return copyFile(filepath.Join(d, name), path)
		},
		Delete: func(c *sdk.Call, name string) error {
			if switched("delete") {
				return fail("delete")
			}
			d, err := folder(c)
			if err != nil {
				return err
			}
			return os.Remove(filepath.Join(d, name))
		},
	}
}

// copyFile copies the file from to the file to, replacing it.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
