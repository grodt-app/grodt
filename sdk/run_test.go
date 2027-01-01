package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run calls a handler with an in-memory core: the handler's SDK calls go to the TestCore, and its answer comes back
// as JSON, as the core receives it over gRPC.
func TestRunCallsAHandlerWithATestCore(t *testing.T) {
	var asked []string
	r := Run(func(p *Plugin) {
		p.View("hello", func(c *Call, _ ViewRequest) (View, error) {
			name, err := c.Settings().Get("name")
			if err != nil {
				return View{}, err
			}
			return View{Nodes: []Element{Node{Type: "Text", Props: map[string]any{"children": W("Hello " + name + "!")}}}}, nil
		})
	}, func(_ context.Context, method string, body json.RawMessage) (any, error) {
		asked = append(asked, method+" "+string(body))
		return map[string]string{"value": "Ada"}, nil
	})
	out, err := r.Call(context.Background(), "views/hello", ViewRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"nodes":[{"type":"Text","props":{"children":[{"text":"Hello Ada!"}]}}]}`; string(out) != want {
		t.Errorf("the view = %s, want %s", out, want)
	}
	if len(asked) != 1 || asked[0] != `setting {"key":"name"}` {
		t.Errorf("the core was asked %q, want one setting call", asked)
	}
}

// Handlers lists the handlers the plugin registered, sorted.
func TestRunListsItsHandlers(t *testing.T) {
	r := Run(func(p *Plugin) {
		p.View("home", func(*Call, ViewRequest) (View, error) { return View{}, nil })
		p.Action("save", func(*Call, ActionRequest) (ActionResult, error) { return CloseResult{}, nil })
	}, nil)
	if got := strings.Join(r.Handlers(), " "); got != "actions/save views/home" {
		t.Errorf("the handlers = %s, want actions/save views/home", got)
	}
}

// A handler the plugin did not register, and an error of the test core, are the call's error.
func TestRunReportsMissingHandlersAndCoreErrors(t *testing.T) {
	r := Run(func(p *Plugin) {
		p.Route("name", func(c *Call, _ json.RawMessage) (any, error) {
			name, err := c.Settings().Get("name")
			return name, err
		})
	}, func(context.Context, string, json.RawMessage) (any, error) {
		return nil, errors.New("the core has no setting name")
	})
	if _, err := r.Call(context.Background(), "views/none", nil); err == nil || !strings.Contains(err.Error(), "the plugin has no views/none") {
		t.Errorf("a missing handler = %v, want the plugin has no views/none", err)
	}
	if _, err := r.Call(context.Background(), "routes/name", nil); err == nil || !strings.Contains(err.Error(), "the core has no setting name") {
		t.Errorf("a failing core = %v, want the core's error", err)
	}
}

// The manifest names every handler the plugin registers: CheckManifest, the check Serve refuses to start with, reports
// every handler the code does not register in one message, and none when the plugin registers them all.
func TestAManifestNamingUnregisteredHandlersIsReported(t *testing.T) {
	dir := t.TempDir()
	manifest := `
id: probe
name: Probe
version: "1.0.0"
description: A probe.
apiVersion: 2
jobs:
  sync: {scope: system}
navigation:
  home: {label: Home, view: home}
`
	if err := os.WriteFile(filepath.Join(dir, "grodt-plugin.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	job := func(*Call, json.RawMessage, json.RawMessage) (JobResult, error) { return Done(""), nil }
	view := func(*Call, ViewRequest) (View, error) { return View{}, nil }
	if err := Run(func(p *Plugin) { p.Job("other", job) }, nil).CheckManifest(dir); err == nil ||
		err.Error() != "the manifest names jobs/sync and views/home, which the plugin does not register" {
		t.Errorf("CheckManifest of a manifest naming a job and a view the plugin does not register = %v, want both", err)
	}
	if err := Run(func(p *Plugin) { p.Job("sync", job); p.View("home", view) }, nil).CheckManifest(dir); err != nil {
		t.Errorf("CheckManifest of a fully registered manifest = %v, want nil", err)
	}
	if err := Run(func(*Plugin) {}, nil).CheckManifest(t.TempDir()); err != nil {
		t.Errorf("CheckManifest of a folder without a manifest = %v, want nil", err)
	}
}
