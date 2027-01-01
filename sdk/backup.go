package sdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/grodt-app/grodt/sdk/wire"
)

// A backup destination: the core makes, encrypts, schedules and prunes backups, and a destination only
// stores them, such as in a bucket. The plugin declares it in its manifest under backupDestinations, which makes it an
// installation plugin, and serves it with the handlers it registers with Plugin.BackupDestination. The core calls them
// from its backup job and from the Backups screen's Test, for no owner.

// BackupFile is a file a backup destination holds: its Name, its Size in bytes, and Time, when it was stored.
type BackupFile = wire.BackupFile

// BackupDestination is what a backup destination does: the protocol of each destination a manifest declares. A file is
// passed by its path, an absolute path in the core's TMPDIR, which the plugin's process shares; a name is a plain file
// name, such as grodt-backup-20261125T033000Z.db.gz.age, which the SDK checks before a handler is called. A handler
// must honour the call's context (Call): Put and Get are given at most 10 minutes, List and Delete 60 seconds.
type BackupDestination struct {
	// Put stores the file at path under name, replacing a file of that name.
	Put func(c *Call, name, path string) error
	// List returns every file the destination holds, of which the core reads only Grodt's names (grodt-backup-…):
	// a folder or bucket shared with other files is safe, as the core never deletes those. None is an empty list.
	List func(c *Call) ([]BackupFile, error)
	// Get writes the file name back to path, creating or replacing it there.
	Get func(c *Call, name, path string) error
	// Delete removes the file name.
	Delete func(c *Call, name string) error
}

// BackupDestination registers d as the backup destination id, which the manifest must declare under
// backupDestinations. Every one of its handlers is required; Serve fails when the manifest declares a destination
// that no call registered.
func (p *Plugin) BackupDestination(id string, d BackupDestination) {
	if d.Put == nil || d.List == nil || d.Get == nil || d.Delete == nil {
		panic(fmt.Sprintf("Plugin.BackupDestination(%q): Put, List, Get and Delete are all required", id))
	}
	file := func(req wire.BackupFileRequest, withPath bool) error {
		if req.Name == "" || req.Name == "." || req.Name == ".." || strings.ContainsAny(req.Name, `/\`) {
			return fmt.Errorf("%q is not a plain file name", req.Name)
		}
		if withPath && !filepath.IsAbs(req.Path) {
			return fmt.Errorf("the path %q is not absolute", req.Path)
		}
		return nil
	}
	prefix := "backup-destinations/" + id + "/"
	p.handlers[prefix+"put"] = handle(func(c *Call, req wire.BackupFileRequest) (any, error) {
		if err := file(req, true); err != nil {
			return nil, err
		}
		c.location = req.Location
		return struct{}{}, d.Put(c, req.Name, req.Path)
	})
	p.handlers[prefix+"list"] = func(c *Call, body json.RawMessage) (any, error) {
		if b := bytes.TrimSpace(body); len(b) > 0 && !bytes.Equal(b, []byte("null")) {
			var req wire.BackupListRequest
			if err := json.Unmarshal(b, &req); err != nil {
				return nil, err
			}
			c.location = req.Location
		}
		files, err := d.List(c)
		if files == nil {
			files = []BackupFile{}
		}
		return files, err
	}
	p.handlers[prefix+"get"] = handle(func(c *Call, req wire.BackupFileRequest) (any, error) {
		if err := file(req, true); err != nil {
			return nil, err
		}
		c.location = req.Location
		return struct{}{}, d.Get(c, req.Name, req.Path)
	})
	p.handlers[prefix+"delete"] = handle(func(c *Call, req wire.BackupFileRequest) (any, error) {
		if err := file(req, false); err != nil {
			return nil, err
		}
		c.location = req.Location
		return struct{}{}, d.Delete(c, req.Name)
	})
}
