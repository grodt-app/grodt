package backup

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk/wire"
)

// ready is a destination's state while it can take a backup.
func ready() (string, error) { return "ready", nil }

func TestPluginDestinationSendsEachMethod(t *testing.T) {
	t.Parallel()
	const (
		name = "grodt-backup-20260101T000000Z.db.gz"
		path = "/tmp/sent"
	)
	for _, c := range []struct {
		method  string
		handler string
		body    string // the JSON body the call sends
		answer  string // the call's answer
		run     func(PluginDestination) error
	}{
		{"put", "put", `{"name":"` + name + `","path":"` + path + `"}`, "",
			func(d PluginDestination) error { return d.Put(context.Background(), name, path) }},
		{"get", "get", `{"name":"` + name + `","path":"` + path + `"}`, "",
			func(d PluginDestination) error { return d.Get(context.Background(), name, path) }},
		{"delete", "delete", `{"name":"` + name + `"}`, "",
			func(d PluginDestination) error { return d.Delete(context.Background(), name) }},
		{"list", "list", "null", `[]`,
			func(d PluginDestination) error { _, err := d.List(context.Background()); return err }},
	} {
		t.Run(c.method, func(t *testing.T) {
			t.Parallel()
			var plugin, handler string
			var body []byte
			d := PluginDestination{Plugin: "vault", ID: "folder", Name: "Probe folder", State: ready,
				Call: func(_ context.Context, gotPlugin, gotHandler string, gotBody []byte) ([]byte, error) {
					plugin, handler, body = gotPlugin, gotHandler, gotBody
					return []byte(c.answer), nil
				}}
			if err := c.run(d); err != nil {
				t.Fatalf("%s: %v", c.method, err)
			}
			if plugin != "vault" || handler != "backup-destinations/folder/"+c.handler {
				t.Errorf("%s called %q of %q, want %q of vault", c.method, handler, plugin, "backup-destinations/folder/"+c.handler)
			}
			if string(body) != c.body {
				t.Errorf("%s sent %q, want %q", c.method, body, c.body)
			}
		})
	}
}

// A location's settings go in each call's body; a destination without location settings sends none with its list.
func TestPluginDestinationSendsItsLocation(t *testing.T) {
	t.Parallel()
	var body []byte
	d := PluginDestination{Plugin: "vault", ID: "folder", Location: map[string]string{"bucket": "probe"}, State: ready,
		Call: func(_ context.Context, _, _ string, b []byte) ([]byte, error) {
			body = b
			return []byte(`[]`), nil
		}}
	if err := d.Put(context.Background(), "grodt-backup-20260101T000000Z.db.gz", "/tmp/sent"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	var put wire.BackupFileRequest
	if err := json.Unmarshal(body, &put); err != nil {
		t.Fatalf("the put body %q: %v", body, err)
	}
	if put.Location["bucket"] != "probe" {
		t.Errorf("the put body %q has no location, want the bucket", body)
	}

	if _, err := d.List(context.Background()); err != nil {
		t.Fatalf("List: %v", err)
	}
	var list wire.BackupListRequest
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("the list body %q: %v", body, err)
	}
	if list.Location["bucket"] != "probe" {
		t.Errorf("the list body %q has no location, want the bucket", body)
	}

	without := d
	without.Location = nil
	if _, err := without.List(context.Background()); err != nil {
		t.Fatalf("List without a location: %v", err)
	}
	if string(body) != "null" {
		t.Errorf("the list body without a location = %q, want a nil body", body)
	}
}

func TestPluginDestinationListDecodesTheAnswer(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d := PluginDestination{Plugin: "vault", ID: "folder", State: ready,
		Call: func(context.Context, string, string, []byte) ([]byte, error) {
			return []byte(`[
				{"name":"grodt-backup-20260101T000000Z.db.gz","size":10,"time":"2026-01-01T00:00:00Z"},
				{"name":"notes.txt","size":3,"time":"2026-01-01T00:00:00Z"},
				{"name":"grodt-backup-test-0123456789abcdef","size":1,"time":"2026-01-01T00:00:00Z"}]`), nil
		}}
	files, err := d.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("List = %+v, want the two Grodt files only", files)
	}
	if f := files[0]; f.Name != "grodt-backup-20260101T000000Z.db.gz" || f.Size != 10 || !f.Time.Equal(at) {
		t.Errorf("the first file = %+v, want the backup's name, size and time", f)
	}
	if f := files[1]; f.Name != "grodt-backup-test-0123456789abcdef" || f.Size != 1 || !f.Time.Equal(at) {
		t.Errorf("the second file = %+v, want the test file's name, size and time", f)
	}
}

func TestPluginDestinationErrors(t *testing.T) {
	t.Parallel()
	down := errors.New("the bucket is down")
	notReady := errors.New("its plugin is not running on this server")
	for _, c := range []struct {
		name  string
		state func() (string, error)
		call  func(context.Context, string, string, []byte) ([]byte, error)
		want  string
	}{
		{"a destination that is not ready", func() (string, error) { return "not_running", notReady },
			func(context.Context, string, string, []byte) ([]byte, error) {
				panic("a destination that is not ready is called")
			}, notReady.Error()},
		{"a plugin error", ready,
			func(context.Context, string, string, []byte) ([]byte, error) { return nil, down }, down.Error()},
		{"a plugin that is not running", ready,
			func(context.Context, string, string, []byte) ([]byte, error) { return nil, plugins.ErrNotRunning },
			"its plugin is not running on this server"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := PluginDestination{Plugin: "vault", ID: "folder", State: c.state, Call: c.call}
			err := d.Put(context.Background(), "grodt-backup-20260101T000000Z.db.gz", "/tmp/sent")
			if err == nil || err.Error() != c.want {
				t.Errorf("%s = %v, want %q", c.name, err, c.want)
			}
		})
	}
}

func TestPluginDestinationTimesOut(t *testing.T) {
	t.Parallel()
	d := PluginDestination{Plugin: "vault", ID: "folder", State: ready,
		Call: func(ctx context.Context, _, _ string, _ []byte) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := d.Delete(ctx, "grodt-backup-20260101T000000Z.db.gz"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a destination that does not answer = %v, want it to time out", err)
	}
}
