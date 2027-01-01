// Package sdk is what a plugin is built with: its own Go module in the core's repository, tagged
// sdk/v1.x.y. A plugin's main calls Serve. The manifest's types are here too, shared with the core, which reads them
// strictly. GUIDE.md, beside this file, is the plugin guide.
package sdk

import "github.com/grodt-app/grodt/sdk/wire"

// APIVersion is the plugin-API major version this SDK and the core speak. A manifest must declare it.
const APIVersion = wire.APIVersion

// Manifest is a plugin's manifest, grodt-plugin.yaml, which the core reads without running any of the plugin's code.
// manifest.json is still read for a plugin built before it. Every key is required except jobs, providers, settings,
// marketDataProviders, collections, instrumentKinds, transactionEntries, accountPanel, navigation,
// backupDestinations, privateNetwork and minGrodtVersion; no other key is allowed. The keys of later milestones
// (hooks, custom screens) are added with them.
type Manifest struct {
	// ID is the name of the plugin's folder too, and matches ^[a-z][a-z0-9-]{0,47}$.
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	// APIVersion is the plugin-API major version the plugin targets; it must be APIVersion.
	APIVersion int `json:"apiVersion"`
	// PrivateNetwork, nil for false, is whether the plugin asks to reach addresses in the server's own network, such
	// as another device or a service on it, which sdk.HTTPClient refuses otherwise. An update that adds it asks for
	// confirmation.
	PrivateNetwork *bool `json:"privateNetwork"`
	// MinGrodtVersion, nil for any Grodt, is the lowest Grodt version the plugin runs on, as X.Y.Z without a v; an
	// older core refuses the plugin.
	MinGrodtVersion *string `json:"minGrodtVersion"`
	// Jobs by name.
	Jobs map[string]Job `json:"jobs"`
	// Providers are the outside services the plugin calls, by name, with their request limits.
	Providers map[string]Provider `json:"providers"`
	// Settings by key, set by a user for the whole installation.
	Settings map[string]Setting `json:"settings"`
	// MarketDataProviders are the market-data providers the plugin implements, by id.
	MarketDataProviders map[string]MarketDataProvider `json:"marketDataProviders"`
	// Collections are the plugin's storage collections, by name.
	Collections map[string]Collection `json:"collections"`
	// InstrumentKinds are the instrument kinds the plugin values, by kind. A kind belongs to the first
	// plugin enabled for it, and stays its own; equity is the core's.
	InstrumentKinds map[string]InstrumentKind `json:"instrumentKinds"`
	// TransactionEntries are the plugin's entries in Add transaction, by name.
	TransactionEntries map[string]TransactionEntry `json:"transactionEntries"`
	// AccountPanel, nil for none, names the plugin's view (Plugin.View) that is its Account panel: the core draws it on
	// the Account screen of each of the user's accounts, under the account's figures, called with the parameter
	// accountId (ViewRequest). A view with no blocks is not drawn, so a plugin shows nothing on an account it has
	// nothing to say about. It asks for nothing a user must confirm.
	AccountPanel *string `json:"accountPanel"`
	// Navigation are the plugin's navigation entries, by entry name: each a tab of the web app's
	// navigation that opens a screen of the plugin's own.
	Navigation map[string]NavigationEntry `json:"navigation"`
	// BackupDestinations are the backup destinations the plugin implements, by id, each served by the
	// handlers it registers with Plugin.BackupDestination. A plugin that declares one serves the whole installation,
	// as one with market-data providers does: a user enables it for everyone, and its calls are for no owner. An
	// update that adds one asks for confirmation.
	BackupDestinations map[string]BackupDestinationInfo `json:"backupDestinations"`
}

// BackupDestinationInfo is a backup destination a plugin declares: Name, 1 to MaxLabel characters, is what the user
// sees on the Backups screen, such as "S3-compatible storage".
type BackupDestinationInfo struct {
	Name string `json:"name"`
	// LocationSettings are the settings each backup location of this destination has, such as a bucket
	// and its keys; a destination that declares them may have many locations, each set by a user on the Backups
	// screen, and its handlers read the location's values with Call.Location; without them it has exactly one
	// location, which uses the plugin's settings.
	LocationSettings map[string]Setting `json:"locationSettings,omitempty"`
}

// NavigationEntry is a tab the plugin adds to the web app's navigation, after Home and before Settings, such as
// "TBSZ": Label, as the user sees it on the tab and as the heading of its screen, and View, the plugin's view
// (Plugin.View) that the screen shows, in the plugin's frame, called with no parameters (ViewRequest). The core lists
// it for each user who enabled the plugin, at /plugins/<plugin id>/<entry name>. An entry asks for nothing a user must
// confirm.
type NavigationEntry struct {
	Label string `json:"label"`
	View  string `json:"view"`
}

// TransactionEntry is an entry the plugin adds to Add transaction, beside the core's types, such as "Government bond":
// Label, as the user sees it, and View, the plugin's view (Plugin.View) that starts its flow. The core lists it for
// each user who enabled the plugin, and opens the view in the plugin's frame, called with the parameter accountId, the
// account Add transaction was opened from, and portfolioId when it was opened for a portfolio (ViewRequest). An entry
// asks for nothing a user must confirm.
type TransactionEntry struct {
	Label string `json:"label"`
	View  string `json:"view"`
}

// InstrumentKind is an instrument kind a plugin declares. Valuation is "plugin", the only one for now: the core calls
// the plugin's handler (Plugin.InstrumentKind) once per figure request, with every position and date. Panel, nil for
// none, names the plugin's view (Plugin.View) that is the Holding panel of the kind: the core draws it on the Holding
// screen of each instrument of the kind, called with the parameter instrumentId and the screen's scope (ViewRequest).
// AssetClass, nil for "other", is what the kind's holdings count as in a portfolio's allocation: one of AssetClasses,
// such as "bonds" for a government bond. A holding counts wholly in it; a user's stock share applies to equities only.
// It asks for nothing a user must confirm, so an update may add or change it.
type InstrumentKind struct {
	Valuation  string  `json:"valuation"`
	Panel      *string `json:"panel"`
	AssetClass *string `json:"assetClass"`
}

// AssetClasses are the asset classes a kind may count as, in the order the allocation lists them.
var AssetClasses = []string{"stocks", "bonds", "cash", "other"}

// Class is the kind's asset class: its AssetClass, or "other" when it gives none.
func (k InstrumentKind) Class() string {
	if k.AssetClass == nil {
		return "other"
	}
	return *k.AssetClass
}

// Job is a job of the plugin. Scope is "system" or "owner". Schedule is a five-field cron expression; without one,
// the job runs only when started. TimeZone is an IANA name, UTC when nil. Timeout is per call, a Go duration such
// as "60s", at most 120 s; 60 s when nil.
type Job struct {
	Scope    string  `json:"scope"`
	Schedule *string `json:"schedule"`
	TimeZone *string `json:"timeZone"`
	Timeout  *string `json:"timeout"`
}

// Provider is an outside service the plugin calls, with how many requests it allows per minute and per day; nil is
// no limit.
type Provider struct {
	PerMinute *int `json:"perMinute"`
	PerDay    *int `json:"perDay"`
}

// Setting is a setting of the plugin. Label is shown to the user, or, for a per-user setting, to each user. A secret
// can be replaced but never read back; a plugin with a required setting unset needs setup. Nil is false for all.
// PerUser makes it each user's own setting, which they set on the Plugins page: only a plugin each user enables may
// declare one.
type Setting struct {
	Label    string `json:"label"`
	Secret   *bool  `json:"secret"`
	Required *bool  `json:"required"`
	PerUser  *bool  `json:"perUser"`
}

// MarketDataProvider is a market-data provider the plugin implements. Name is shown to the user, as in the order
// of providers.
type MarketDataProvider struct {
	Name string `json:"name"`
}

// Collection is a storage collection of the plugin: documents, each a JSON object under a key of its
// own, which the core keeps for each owner, or once for the whole installation when Shared. Indexed are the fields a
// query filters and orders by, at most MaxIndexed, each by name with its type: "string", "decimal" or "date". Every
// document put into the collection must hold each of them at its top level, as that type. Nil is none: the documents
// are then got by key, or listed in the order of their keys.
//
// A shared collection, such as a catalogue every user reads, has one set of documents, which belong to no owner: every
// call of the plugin reads them, and only its system jobs write them. Nil is false.
type Collection struct {
	Shared  *bool             `json:"shared"`
	Indexed map[string]string `json:"indexed"`
}

// MaxIndexed is the most indexed fields a collection may declare.
const MaxIndexed = 4
