package plugins_test

import (
	"encoding/json"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

func TestMergeListsAPluginFoundInBothAsInvalid(t *testing.T) {
	folders := []plugins.Found{
		{Folder: "double", Dir: "/folder/double", Source: "folder", Manifest: &sdk.Manifest{}},
		{Folder: "only-folder", Dir: "/folder/only-folder", Source: "folder"},
	}
	cache := []plugins.Found{
		{Folder: "double", Dir: "/cache/double", Source: "cache"},
		{Folder: "only-cache", Dir: "/cache/only-cache", Source: "cache"},
	}
	got := plugins.Merge(folders, cache)
	if len(got) != 3 {
		t.Fatalf("Merge = %+v, want one item for each of the 3 ids", got)
	}
	both := got[0]
	if both.Folder != "double" || both.Source != "both" || both.Dir != "/folder/double" || both.Manifest != nil ||
		both.Err == nil || both.Err.Error() != "Installed twice: remove one." {
		t.Errorf("the plugin in both = %+v, want invalid at the folder's copy", both)
	}
	for i, want := range []struct{ folder, source string }{{"only-cache", "cache"}, {"only-folder", "folder"}} {
		if p := got[i+1]; p.Folder != want.folder || p.Source != want.source || p.Err != nil {
			t.Errorf("item %d = %+v, want %s from the %s", i+1, p, want.folder, want.source)
		}
	}
}

const valid = `{
  "id": "example", "name": "Example", "version": "1.0.0", "description": "Prices.", "apiVersion": 2,
  "jobs": {"quotes": {"scope": "system", "schedule": "0 22 * * 1-5", "timeZone": "Europe/Budapest", "timeout": "90s"}},
  "providers": {"example-api": {"perMinute": 5, "perDay": 25}},
  "settings": {"apiKey": {"label": "API key", "secret": true, "required": true}},
  "marketDataProviders": {"example": {"name": "Example Finance"}},
  "collections": {"purchases": {"indexed": {"settled": "date"}}},
  "instrumentKinds": {"hu-gov-bond": {"valuation": "plugin"}},
  "backupDestinations": {"bucket": {"name": "Example bucket"}},
  "privateNetwork": true
}`

func TestAddedIsWhatAManifestAsksForBeyondWhatWasConfirmed(t *testing.T) {
	read := func(body string) api.PluginAsks {
		m, err := manifest.Read("example", []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		return plugins.Asks(m)
	}
	bare := read(`{"apiVersion":2,"id":"example","name":"E","version":"1","description":"D"}`)
	full := read(valid)
	oneJob := read(`{"apiVersion":2,"id":"example","name":"E","version":"1","description":"D","jobs":{"quotes":{"scope":"owner"}}}`)
	otherJob := read(`{"apiVersion":2,"id":"example","name":"E","version":"1","description":"D","jobs":{"coupons":{"scope":"owner"}}}`)
	var beforeCollections api.PluginAsks // a row confirmed before collections were asked for
	if err := json.Unmarshal([]byte(`{"jobs":["quotes"],"providers":["example-api"],"settings":["apiKey"],"marketDataProviders":["example"]}`), &beforeCollections); err != nil {
		t.Fatal(err)
	}
	var beforeKinds api.PluginAsks // a row confirmed before instrument kinds were asked for
	if err := json.Unmarshal([]byte(`{"jobs":["quotes"],"providers":["example-api"],"settings":["apiKey"],"marketDataProviders":["example"],"collections":["purchases"]}`), &beforeKinds); err != nil {
		t.Fatal(err)
	}
	var beforeDestinations api.PluginAsks // a row confirmed before backup destinations were asked for
	if err := json.Unmarshal([]byte(`{"jobs":["quotes"],"providers":["example-api"],"settings":["apiKey"],"marketDataProviders":["example"],"collections":["purchases"],"instrumentKinds":["hu-gov-bond"]}`), &beforeDestinations); err != nil {
		t.Fatal(err)
	}
	beforeNetwork := full // a row confirmed before private networks were asked for
	beforeNetwork.PrivateNetwork = false
	for _, c := range []struct {
		name            string
		asks, confirmed api.PluginAsks
		want            string // the added asks as JSON, or "null"
	}{
		{"nothing asked, nothing confirmed", bare, api.PluginAsks{}, "null"},
		{"the same", full, full, "null"},
		{"less than confirmed", bare, full, "null"},
		{"everything new, from a row that confirmed nothing", full, api.PluginAsks{},
			`{"jobs":["quotes"],"providers":["example-api"],"settings":["apiKey"],"marketDataProviders":["example"],"collections":["purchases"],"instrumentKinds":["hu-gov-bond"],"backupDestinations":["bucket"],"privateNetwork":true}`},
		{"more than confirmed", full, oneJob,
			`{"jobs":[],"providers":["example-api"],"settings":["apiKey"],"marketDataProviders":["example"],"collections":["purchases"],"instrumentKinds":["hu-gov-bond"],"backupDestinations":["bucket"],"privateNetwork":true}`},
		{"a collection is new to a row from before collections", full, beforeCollections,
			`{"jobs":[],"providers":[],"settings":[],"marketDataProviders":[],"collections":["purchases"],"instrumentKinds":["hu-gov-bond"],"backupDestinations":["bucket"],"privateNetwork":true}`},
		{"a kind is new to a row from before instrument kinds", full, beforeKinds,
			`{"jobs":[],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":["hu-gov-bond"],"backupDestinations":["bucket"],"privateNetwork":true}`},
		{"a destination is new to a row from before backup destinations", full, beforeDestinations,
			`{"jobs":[],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":[],"backupDestinations":["bucket"],"privateNetwork":true}`},
		{"private networks are new to a row from before them", full, beforeNetwork,
			`{"jobs":[],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":true}`},
		{"a renamed job is new", otherJob, oneJob, `{"jobs":["coupons"],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":false}`},
	} {
		b, _ := json.Marshal(plugins.Added(c.asks, c.confirmed))
		if string(b) != c.want {
			t.Errorf("%s: Added = %s, want %s", c.name, b, c.want)
		}
	}
	if b, _ := json.Marshal(bare); string(b) != `{"jobs":[],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":false}` {
		t.Errorf("a manifest that asks for nothing asks for %s, want empty lists", b)
	}
}

func TestMinVersionError(t *testing.T) {
	min := func(v string) *string { return &v }
	for _, c := range []struct {
		name string
		min  *string
		core string
		want string // the refusal, or ""
	}{
		{"no minimum", nil, "0.1.0", ""},
		{"newer than its minimum", min("0.5.0"), "0.6.0", ""},
		{"older than its minimum", min("0.5.0"), "0.4.0",
			"This plugin needs Grodt 0.5.0 or later; this is 0.4.0."},
		{"its minimum exactly", min("0.5.0"), "v0.5.0", ""},
		{"a development build is newest", min("999.0.0"), "dev", ""},
		{"a git describe after a tag is a development build", min("999.0.0"), "v0.5.0-3-gabc123", ""},
		{"a dirty git describe after a tag is a development build", min("999.0.0"), "v0.5.0-3-gabc123-dirty", ""},
		{"a pre-release tag is compared", min("0.5.0"), "v0.5.0-rc.1",
			"This plugin needs Grodt 0.5.0 or later; this is v0.5.0-rc.1."},
		{"a pre-release tag newer than its minimum", min("0.5.0-rc.1"), "v0.5.0", ""},
	} {
		err := plugins.MinVersionError(&sdk.Manifest{MinGrodtVersion: c.min}, c.core)
		switch {
		case err == nil && c.want != "":
			t.Errorf("%s: MinVersionError = nil, want %q", c.name, c.want)
		case err != nil && err.Error() != c.want:
			t.Errorf("%s: MinVersionError = %q, want %q", c.name, err, c.want)
		}
	}
}
