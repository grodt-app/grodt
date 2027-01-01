package backup

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk/wire"
)

// How long a plugin destination's calls may take: a file's transfer, and the rest.
const (
	transferTimeout = 10 * time.Minute
	callTimeout     = time.Minute
)

// State says how a plugin destination can take a backup now: "ready"; or "needs_setup" when a setting its plugin
// requires is not set, which a user sets on the Plugins page; or "not_running", with why, reason being the host's
// (nil for none).
func State(needsSetup, running bool, reason *string) (string, error) {
	if needsSetup {
		return "needs_setup", errors.New("a setting its plugin requires is not set: set it on the Plugins page")
	}
	if !running {
		why := "its plugin is not running on this server"
		if reason != nil {
			why += ": " + *reason
		}
		return "not_running", errors.New(why)
	}
	return "ready", nil
}

// Call calls the handler of the plugin plugin for the whole installation, such as
// "backup-destinations/<destination>/put", with the JSON body, and returns its JSON answer. The server
// passes its plugin call.
type Call func(ctx context.Context, plugin, handler string, body []byte) ([]byte, error)

// PluginDestination is the backup destination id of the plugin plugin (sdk.BackupDestination), called for
// no owner, with each file passed by its path in TMPDIR, which the plugin's process shares. Location are the settings of
// the location it is called for, by key, nil for a destination without location settings. It calls the
// plugin only while its state is ready, and otherwise fails with why it is not.
type PluginDestination struct {
	Plugin, ID, Name string
	Location         map[string]string
	State            func() (string, error)
	Call             Call
}

// call calls the destination's handler, such as "put", with body, within timeout, and decodes its answer into out
// (nil for none).
func (d PluginDestination) call(ctx context.Context, handler string, timeout time.Duration, body, out any) error {
	if state, why := d.State(); state != "ready" {
		return why
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := d.Call(ctx, d.Plugin, "backup-destinations/"+d.ID+"/"+handler, b)
	if errors.Is(err, plugins.ErrNotRunning) {
		return errors.New("its plugin is not running on this server")
	} else if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res, out)
}

func (d PluginDestination) Put(ctx context.Context, name, path string) error {
	return d.call(ctx, "put", transferTimeout, wire.BackupFileRequest{Location: d.Location, Name: name, Path: path}, nil)
}

func (d PluginDestination) Get(ctx context.Context, name, path string) error {
	return d.call(ctx, "get", transferTimeout, wire.BackupFileRequest{Location: d.Location, Name: name, Path: path}, nil)
}

func (d PluginDestination) Delete(ctx context.Context, name string) error {
	return d.call(ctx, "delete", callTimeout, wire.BackupFileRequest{Location: d.Location, Name: name}, nil)
}

// List lists the destination's Grodt backups and test files: any other name it answers, a file of the folder or bucket
// it shares, is left out, so the core never shows or deletes it. A location's settings go in the list's body; a
// destination without location settings is sent none.
func (d PluginDestination) List(ctx context.Context) ([]File, error) {
	var listed []wire.BackupFile
	var body any
	if d.Location != nil {
		body = wire.BackupListRequest{Location: d.Location}
	}
	if err := d.call(ctx, "list", callTimeout, body, &listed); err != nil {
		return nil, err
	}
	files := []File{}
	for _, f := range listed {
		if IsName(f.Name) || IsTestName(f.Name) {
			files = append(files, File{Name: f.Name, Size: f.Size, Time: f.Time})
		}
	}
	return files, nil
}
