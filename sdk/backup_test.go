package sdk

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// The SDK checks what the core sends a backup destination before its handler runs: a path that is not absolute, or a
// name that is not a plain file name, never reaches it.
func TestABackupDestinationGetsOnlyAbsolutePathsAndPlainNames(t *testing.T) {
	p := &Plugin{handlers: map[string]Handler{}}
	var called []string
	p.BackupDestination("folder", BackupDestination{
		Put:    func(_ *Call, name, path string) error { called = append(called, "put "+name+" "+path); return nil },
		List:   func(*Call) ([]BackupFile, error) { return nil, nil },
		Get:    func(_ *Call, name, path string) error { called = append(called, "get "+name+" "+path); return nil },
		Delete: func(_ *Call, name string) error { called = append(called, "delete "+name); return nil },
	})
	for _, c := range []struct{ handler, body, refused string }{
		{"put", `{"name": "grodt-backup-x", "path": "tmp/file"}`, `the path "tmp/file" is not absolute`},
		{"put", `{"name": "grodt-backup-x"}`, `the path "" is not absolute`},
		{"get", `{"name": "grodt-backup-x", "path": "../file"}`, `the path "../file" is not absolute`},
		{"put", `{"name": "../grodt-backup-x", "path": "/tmp/file"}`, `"../grodt-backup-x" is not a plain file name`},
		{"get", `{"name": "", "path": "/tmp/file"}`, `"" is not a plain file name`},
		{"delete", `{"name": ".."}`, `".." is not a plain file name`},
		{"delete", `{"name": "a\\b"}`, `"a\\b" is not a plain file name`},
		{"put", `{"name": "grodt-backup-x", "path": "/tmp/file"}`, ""},
		{"get", `{"name": "grodt-backup-x", "path": "/tmp/back"}`, ""},
		{"delete", `{"name": "grodt-backup-x"}`, ""},
	} {
		_, err := p.handlers["backup-destinations/folder/"+c.handler](&Call{}, json.RawMessage(c.body))
		if c.refused == "" && err != nil || c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)) {
			t.Errorf("%s %s = %v, want refused %q", c.handler, c.body, err, c.refused)
		}
	}
	want := []string{"put grodt-backup-x /tmp/file", "get grodt-backup-x /tmp/back", "delete grodt-backup-x"}
	if strings.Join(called, "; ") != strings.Join(want, "; ") {
		t.Errorf("the handlers were called with %q, want %q", called, want)
	}
	files, err := p.handlers["backup-destinations/folder/list"](&Call{}, nil)
	if b, _ := json.Marshal(files); err != nil || string(b) != "[]" {
		t.Errorf("list of no files = %s, %v; want []", b, err)
	}
}

// A backup destination's handlers see the location the call is for; a call that carries none, such as an
// older core's, leaves Location nil.
func TestABackupDestinationSeesItsLocation(t *testing.T) {
	p := &Plugin{handlers: map[string]Handler{}}
	var got map[string]string
	p.BackupDestination("folder", BackupDestination{
		Put: func(c *Call, _, _ string) error { got = c.Location(); return nil },
		List: func(c *Call) ([]BackupFile, error) {
			got = c.Location()
			return []BackupFile{{Name: "grodt-backup-x"}}, nil
		},
		Get:    func(c *Call, _, _ string) error { got = c.Location(); return nil },
		Delete: func(c *Call, _ string) error { got = c.Location(); return nil },
	})
	for _, c := range []struct {
		handler, body string
		files         int
		location      string
	}{
		{"put", `{"name": "grodt-backup-x", "path": "/tmp/x", "location": {"bucket": "b"}}`, 0, "b"},
		{"put", `{"name": "grodt-backup-x", "path": "/tmp/x"}`, 0, ""},
		{"get", `{"name": "grodt-backup-x", "path": "/tmp/x", "location": {"bucket": "b"}}`, 0, "b"},
		{"delete", `{"name": "grodt-backup-x", "location": {"bucket": "b"}}`, 0, "b"},
		{"list", `{"location": {"bucket": "b"}}`, 1, "b"},
		{"list", ``, 1, ""},
		{"list", `null`, 1, ""},
	} {
		got = map[string]string{"unset": "unset"} // a handler that is not called leaves it
		out, err := p.handlers["backup-destinations/folder/"+c.handler](&Call{}, json.RawMessage(c.body))
		want := map[string]string(nil)
		if c.location != "" {
			want = map[string]string{"bucket": c.location}
		}
		if (c.location == "" && got != nil) || !maps.Equal(got, want) || err != nil {
			t.Errorf("%s %s saw location %v, %v; want %v", c.handler, c.body, got, err, want)
		}
		if files, ok := out.([]BackupFile); c.handler == "list" && (!ok || len(files) != c.files) {
			t.Errorf("%s %s answered %v, want %d files", c.handler, c.body, out, c.files)
		}
	}
}
