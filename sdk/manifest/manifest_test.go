package manifest_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk/manifest"
)

const valid = `{
  "id": "example", "name": "Example", "version": "1.0.0", "description": "Prices.", "apiVersion": 2,
  "jobs": {"quotes": {"scope": "system", "schedule": "0 22 * * 1-5", "timeZone": "Europe/Budapest", "timeout": "90s"}},
  "providers": {"example-api": {"perMinute": 5, "perDay": 25}},
  "settings": {"apiKey": {"label": "API key", "secret": true, "required": true}},
  "marketDataProviders": {"example": {"name": "Example Finance"}},
  "collections": {"purchases": {"indexed": {"series": "string", "amount": "decimal", "settled": "date"}}, "notes": {}},
  "instrumentKinds": {"hu-gov-bond": {"valuation": "plugin", "panel": "bond-panel"}, "fund": {"valuation": "plugin"}},
  "transactionEntries": {"bond": {"label": "Government bond", "view": "bond-flow"}},
  "accountPanel": "account-panel",
  "navigation": {"overview": {"label": "Overview", "view": "overview-view"}},
  "backupDestinations": {"bucket": {"name": "Example bucket"}}
}`

func TestReadRefusesAManifestWhoseAliasesExpandTooFar(t *testing.T) {
	body := "name: &big " + strings.Repeat("x", 100000) + "\nlist:\n" + strings.Repeat("- *big\n", 200)
	_, err := manifest.Read("example", []byte(body))
	if err == nil || err.Error() != "the manifest is larger than 4 MB once its YAML aliases are expanded" {
		t.Fatalf("got %v, want the refusal of a manifest whose aliases expand too far", err)
	}
}

func TestReadRefusesAliasedBinaryWithoutDecodingIt(t *testing.T) {
	body := "x: &big !!binary " + strings.Repeat("QUFB", 100000) + "\nlist:\n" + strings.Repeat("- *big\n", 2000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := manifest.Read("example", []byte(body))
	runtime.ReadMemStats(&after)
	if err == nil || err.Error() != "the manifest is larger than 4 MB once its YAML aliases are expanded" {
		t.Fatalf("got %v, want the refusal of a manifest whose aliases expand too far", err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated >= 64<<20 {
		t.Fatalf("allocated %d bytes, want less than 64 MiB", allocated)
	}
}

func TestReadRefusesAManifestThatContainsItself(t *testing.T) {
	if _, err := manifest.Read("example", []byte("x: &a [*a]")); err == nil {
		t.Fatal("got no error, want a refusal of a manifest that contains itself")
	}
}

func TestReadTakesAManifestWithAliases(t *testing.T) {
	body := strings.Replace(valid, `"name": "Example"`, `"name": &name "Example"`, 1)
	body = strings.Replace(body, `"description": "Prices."`, `"description": *name`, 1)
	m, err := manifest.Read("example", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Example" || m.Description != "Example" {
		t.Errorf("name = %q, description = %q, want both Example", m.Name, m.Description)
	}
}

func TestReadAcceptsAValidManifest(t *testing.T) {
	shared := strings.Replace(valid, `"notes": {}`, `"notes": {"shared": true}`, 1)
	for _, body := range []string{valid, shared, `{"apiVersion":2,"id":"example","name":"E","version":"1","description":"D"}`} {
		m, err := manifest.Read("example", []byte(body))
		if err != nil || m.ID != "example" || m.APIVersion != 2 {
			t.Fatalf("%s: got %+v, %v", body, m, err)
		}
	}
}

// A backup destination is declared by its id with the name a user sees.
func TestReadTakesBackupDestinations(t *testing.T) {
	m, err := manifest.Read("example", []byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := m.BackupDestinations["bucket"]; !ok || d.Name != "Example bucket" || len(m.BackupDestinations) != 1 {
		t.Errorf("backupDestinations = %+v, want bucket named Example bucket", m.BackupDestinations)
	}
}

// A backup destination may declare the settings each of its locations has.
func TestReadTakesLocationSettings(t *testing.T) {
	body := strings.Replace(valid, `"backupDestinations": {"bucket": {"name": "Example bucket"}}`,
		`"backupDestinations": {"bucket": {"name": "Example bucket", "locationSettings": `+
			`{"bucket": {"label": "Bucket", "required": true}, "secretKey": {"label": "Secret key", "secret": true}}}}`, 1)
	m, err := manifest.Read("example", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	settings := m.BackupDestinations["bucket"].LocationSettings
	if len(settings) != 2 ||
		settings["bucket"].Required == nil || !*settings["bucket"].Required ||
		settings["secretKey"].Secret == nil || !*settings["secretKey"].Secret {
		t.Errorf("locationSettings = %+v, want bucket required and secretKey secret", settings)
	}
}

// A kind's asset class is one of the four, and other when the manifest leaves it out.
func TestReadTakesAKindsAssetClassAndOtherWhenLeftOut(t *testing.T) {
	for _, class := range []string{"stocks", "bonds", "cash", "other"} {
		body := strings.Replace(valid, `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "plugin", "assetClass": "`+class+`"}`, 1)
		m, err := manifest.Read("example", []byte(body))
		if err != nil {
			t.Fatalf("assetClass %s: %v", class, err)
		}
		if got := m.InstrumentKinds["fund"].Class(); got != class {
			t.Errorf("assetClass %s reads as %s", class, got)
		}
	}
	m, err := manifest.Read("example", []byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.InstrumentKinds["fund"].Class(); got != "other" {
		t.Errorf("a kind without an asset class counts as %s, want other", got)
	}
}

// "user" is the ledger's source of the owner's own writes, so no plugin may have that id.
func TestReadRefusesTheIDUser(t *testing.T) {
	body := strings.Replace(valid, `"id": "example"`, `"id": "user"`, 1)
	_, err := manifest.Read("user", []byte(body))
	if err == nil || err.Error() != `id: must not be "user", the source of the owner's own transactions` {
		t.Fatalf("got %v, want the refusal of the id \"user\"", err)
	}
}

func TestReadRefuses(t *testing.T) {
	for _, c := range []struct{ name, from, to, message string }{
		{"not an object", valid, `[]`, "must hold one mapping of keys"},
		{"no apiVersion", `"apiVersion": 2`, `"apiVersions": 2`, "apiVersion: is required; this Grodt supports 2"},
		{"a wrong apiVersion before an unknown key", `"apiVersion": 2`, `"apiVersion": 3, "hooks": {}`, "apiVersion: must be 2"},
		{"a string apiVersion", `"apiVersion": 2`, `"apiVersion": "2"`, "apiVersion: must be 2"},
		{"an unknown key", `"apiVersion": 2`, `"apiVersion": 2, "hooks": {}`, "hooks: is not a field"},
		{"a wrongly cased key", `"name"`, `"Name"`, `did you mean "name"?`},
		{"a missing key", `"version": "1.0.0", `, ``, "version: is required"},
		{"an invalid id", `"id": "example"`, `"id": "Example"`, "id: must match"},
		{"an id that is not the folder", `"id": "example"`, `"id": "other"`, `id: must equal the name of the plugin's folder, "example"`},
		{"an empty name", `"name": "Example"`, `"name": " "`, "name: must not be empty"},
		{"an unknown key in a job", `"timeout": "90s"`, `"timeout": "90s", "retries": 3`, "jobs.quotes.retries: is not a field"},
		{"a job's name", `"quotes"`, `"Quotes"`, "jobs.Quotes: must match"},
		{"a job's scope", `"scope": "system"`, `"scope": "user"`, "jobs.quotes.scope: must be system or owner"},
		{"a job's schedule", `"0 22 * * 1-5"`, `"0 22 * *"`, "jobs.quotes.schedule: must be a cron expression of five fields, such as \"0 22 * * 1-5\": 4 fields, not 5"},
		{"a job's schedule out of range", `"0 22 * * 1-5"`, `"0 24 * * 1-5"`, `jobs.quotes.schedule: must be a cron expression of five fields, such as "0 22 * * 1-5": hour "24": "24" is not a value from 0 to 23`},
		{"a job's time zone", `"Europe/Budapest"`, `"Mars/Olympus"`, "jobs.quotes.timeZone: must be an IANA time zone"},
		{"a job's timeout", `"90s"`, `"121s"`, "jobs.quotes.timeout: must be a duration"},
		{"a provider's limit", `"perMinute": 5`, `"perMinute": 0`, "providers.example-api.perMinute: must be at least 1"},
		{"a provider's limit as a string", `"perDay": 25`, `"perDay": "25"`, "providers.example-api.perDay: must be a whole number"},
		{"a setting's key", `"apiKey"`, `"api-key"`, "settings.api-key: must match"},
		{"a setting without a label", `"label": "API key", `, ``, "settings.apiKey.label: is required"},
		{"a per-user setting on an installation plugin", `"required": true`, `"required": true, "perUser": true`, "settings.apiKey.perUser: an installation-wide plugin has no per-user settings"},
		{"a market-data provider's id", `"example": {"name"`, `"Example": {"name"`, "marketDataProviders.Example: must match"},
		{"a market-data provider without a name", `"name": "Example Finance"`, `"name": ""`, "marketDataProviders.example.name: must not be empty"},
		{"a collection's name", `"purchases"`, `"Purchases"`, "collections.Purchases: must match"},
		{"an unknown key in a collection", `"notes": {}`, `"notes": {"scope": "shared"}`, "collections.notes.scope: is not a field"},
		{"a collection's shared that is not a boolean", `"notes": {}`, `"notes": {"shared": "yes"}`, "collections.notes.shared: must be true or false"},
		{"an indexed field's name", `"series": "string"`, `"series-code": "string"`, "collections.purchases.indexed.series-code: must match"},
		{"an indexed field's type", `"amount": "decimal"`, `"amount": "number"`, `collections.purchases.indexed.amount: must be "string", "decimal" or "date", not "number"`},
		{"an indexed field's type that is not a string", `"settled": "date"`, `"settled": 1`, "collections.purchases.indexed.settled: must be a string"},
		{"too many indexed fields", `"settled": "date"`, `"settled": "date", "a": "date", "b": "date"`, "collections.purchases.indexed: must name at most 4 fields, not 5"},
		{"a kind's name", `"hu-gov-bond"`, `"HU bond"`, "instrumentKinds.HU bond: must match"},
		{"the core's kind", `"hu-gov-bond"`, `"equity"`, "instrumentKinds.equity: is the core's own kind"},
		{"a kind's valuation", `"hu-gov-bond": {"valuation": "plugin"`, `"hu-gov-bond": {"valuation": "price"`, "instrumentKinds.hu-gov-bond.valuation: must be plugin"},
		{"a kind valued by quotes, for now", `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "quotes"}`, "instrumentKinds.fund.valuation: must be plugin"},
		{"a kind without a valuation", `"fund": {"valuation": "plugin"}`, `"fund": {}`, "instrumentKinds.fund.valuation: is required"},
		{"a kind's panel", `"bond-panel"`, `"Bond panel"`, "instrumentKinds.hu-gov-bond.panel: must match"},
		{"an unknown key in a kind", `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "plugin", "class": "bonds"}`, "instrumentKinds.fund.class: is not a field"},
		{"an unknown asset class", `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "plugin", "assetClass": "equity"}`, `instrumentKinds.fund.assetClass: must be "stocks", "bonds", "cash" or "other", not "equity"`},
		{"an asset class in capitals", `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "plugin", "assetClass": "Bonds"}`, `instrumentKinds.fund.assetClass: must be "stocks", "bonds", "cash" or "other", not "Bonds"`},
		{"an empty asset class", `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "plugin", "assetClass": ""}`, `instrumentKinds.fund.assetClass: must be "stocks", "bonds", "cash" or "other", not ""`},
		{"an asset class that is not a string", `"fund": {"valuation": "plugin"}`, `"fund": {"valuation": "plugin", "assetClass": ["bonds"]}`, "instrumentKinds.fund.assetClass: must be a string"},
		{"an entry's name", `"bond": {"label"`, `"Bond": {"label"`, "transactionEntries.Bond: must match"},
		{"an entry's empty label", `"Government bond"`, `" "`, "transactionEntries.bond.label: must not be empty"},
		{"an entry's long label", `"Government bond"`, `"` + strings.Repeat("x", 201) + `"`, "transactionEntries.bond.label: must be at most 200 characters, not 201"},
		{"an entry's view", `"bond-flow"`, `"Bond flow"`, "transactionEntries.bond.view: must match"},
		{"an entry without a view", `, "view": "bond-flow"`, ``, "transactionEntries.bond.view: is required"},
		{"the account panel's view", `"account-panel"`, `"Account panel"`, "accountPanel: must match ^[a-z][a-z0-9-]{0,47}$"},
		{"an account panel that is not a name", `"account-panel"`, `{"view": "account-panel"}`, "accountPanel: must be a string"},
		{"a navigation entry's name", `"overview": {"label"`, `"Overview": {"label"`, "navigation.Overview: must match ^[a-z][a-z0-9-]{0,47}$"},
		{"a navigation entry's empty label", `"Overview"`, `" "`, "navigation.overview.label: must not be empty"},
		{"a navigation entry without a label", `"label": "Overview", `, ``, "navigation.overview.label: is required"},
		{"a navigation entry's long label", `"Overview"`, `"` + strings.Repeat("x", 201) + `"`, "navigation.overview.label: must be at most 200 characters, not 201"},
		{"a navigation entry's view", `"overview-view"`, `"Overview view"`, "navigation.overview.view: must match ^[a-z][a-z0-9-]{0,47}$"},
		{"a navigation entry without a view", `, "view": "overview-view"`, ``, "navigation.overview.view: is required"},
		{"an unknown key in a navigation entry", `"view": "overview-view"`, `"view": "overview-view", "icon": "tax"`, "navigation.overview.icon: is not a field"},
		{"a backup destination's id", `"bucket": {"name"`, `"Bucket": {"name"`, "backupDestinations.Bucket: must match ^[a-z][a-z0-9-]{0,47}$"},
		{"a backup destination's id with a dot", `"bucket": {"name"`, `"my.bucket": {"name"`, "backupDestinations.my.bucket: must match ^[a-z][a-z0-9-]{0,47}$"},
		{"a backup destination's empty name", `"Example bucket"`, `" "`, "backupDestinations.bucket.name: must not be empty"},
		{"a backup destination without a name", `{"name": "Example bucket"}`, `{}`, "backupDestinations.bucket.name: is required"},
		{"a backup destination's long name", `"Example bucket"`, `"` + strings.Repeat("x", 201) + `"`, "backupDestinations.bucket.name: must be at most 200 characters, not 201"},
		{"an unknown key in a backup destination", `"name": "Example bucket"`, `"name": "Example bucket", "keep": 7`, "backupDestinations.bucket.keep: is not a field"},
		{"backup destinations that are a list", `{"bucket": {"name": "Example bucket"}}`, `[{"name": "Example bucket"}]`, "backupDestinations: must be an object"},
		{"a location setting's key", `"name": "Example bucket"}}`, `"name": "Example bucket", "locationSettings": {"Bad Key": {"label": "Bucket"}}}}`, "backupDestinations.bucket.locationSettings.Bad Key: must match ^[a-z][a-zA-Z0-9]{0,47}$"},
		{"a location setting's empty label", `"name": "Example bucket"}}`, `"name": "Example bucket", "locationSettings": {"bucket": {"label": " "}}}}`, "backupDestinations.bucket.locationSettings.bucket.label: must not be empty"},
		{"a location setting for a user", `"name": "Example bucket"}}`, `"name": "Example bucket", "locationSettings": {"bucket": {"label": "Bucket", "perUser": true}}}}`, "backupDestinations.bucket.locationSettings.bucket.perUser: a location setting is the location's, not a user's"},
		{"navigation that is a list", `{"overview": {"label": "Overview", "view": "overview-view"}}`, `[{"label": "Overview", "view": "overview-view"}]`, "navigation: must be an object"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := strings.Replace(valid, c.from, c.to, 1)
			if body == valid {
				t.Fatalf("%q is not in the manifest", c.from)
			}
			if _, err := manifest.Read("example", []byte(body)); err == nil || !strings.Contains(err.Error(), c.message) {
				t.Fatalf("got %v, want ...%s...", err, c.message)
			}
		})
	}
}
