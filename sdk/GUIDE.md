# Writing a Grodt plugin

This is the guide for a plugin author, and for the AI assistant that helps them. It covers the SDK at the version of
this file: `github.com/grodt-app/grodt/sdk`, in the `sdk/` folder of the `grodt` repository.

Every Go example below is a piece of [`guide_example_test.go`](guide_example_test.go), beside this file. The SDK's tests
build that file, read the guide's manifests with the core's own reader, and check that the guide still names every
manifest key and every SDK call. So the examples compile, and the guide cannot silently fall behind the SDK.

The examples are three plugins:

- **`fixed`**, fixed-rate notes: a plugin each user enables for themselves, with its own instrument kind. It has a
  navigation entry, an Add-transaction entry with a live form, an action that commits a batch, a Holding panel, an
  Account panel, an owner job that converges interest rows, a system job that fills a shared collection, a route
  and a valuation handler.
- **`demo-quotes`**, a market-data provider for an imagined quote service with a key.
- **`folder`**, a backup destination that keeps backups in another folder.

Words are those of Grodt's `GLOSSARY.md`: owner, account, portfolio, transaction, instrument, kind, position, lot,
holding, view, node, form, action, flow, collection, document, job, run, batch.

## Contents

1. [What a plugin is](#what-a-plugin-is)
2. [Start: grodt-plugin new](#start-grodt-plugin-new)
3. [The manifest](#the-manifest)
4. [How the core calls a plugin](#how-the-core-calls-a-plugin)
5. [Places](#places)
6. [Views](#views)
7. [Forms, actions and flows](#forms-actions-and-flows)
8. [The ledger: rows, the batch and converge](#the-ledger-rows-the-batch-and-converge)
9. [Storage](#storage)
10. [Jobs](#jobs)
11. [Settings and limits](#settings-and-limits)
12. [Plugin-valued kinds and asset classes](#plugin-valued-kinds-and-asset-classes)
13. [Market-data providers](#market-data-providers)
14. [Backup destinations](#backup-destinations)
15. [Routes](#routes)
16. [Testing a plugin](#testing-a-plugin)
17. [Build, install, update and release](#build-install-update-and-release)
18. [Traps](#traps)
19. [Every SDK call](#every-sdk-call)
20. [Not built yet](#not-built-yet)

## What a plugin is

A plugin is a Go program that adds knowledge to Grodt: an instrument kind, a tax wrapper, a price source, a place to
keep backups. It is trusted as much as Grodt itself. It may use any library, files and the network.

- The core owns the ledger, cash, accounts, owners and the figures. A plugin never touches the database. It reads and
  writes through SDK calls, which the core checks as it checks the user's own requests.
- Each enabled plugin runs as its own process. The core starts it, talks to it over gRPC (hashicorp/go-plugin), and
  kills and restarts it when it hangs, loops or crashes. The rest of Grodt keeps working.
- A plugin is a folder named by its id, holding `grodt-plugin.yaml` and `bin/<os>-<arch>` binaries. A plugin built
  before that file has `manifest.json` instead, which is still read. The core reads the manifest without running any of
  the plugin's code, so the manifest says everything the core must know while the process is down.
- Plugins never import each other. The core never names a plugin.

## Start: grodt-plugin new

The plugin template is a command of the SDK's build tool:

```sh
go run github.com/grodt-app/grodt/sdk/cmd/grodt-plugin@vX.Y.Z new <id>
```

`<id>` matches `^[a-z][a-z0-9-]{0,47}$`. It writes the folder `plugin-<id>` (`-dir` for another; refused when it
exists and is not empty), with the module `github.com/grodt-app/plugin-<id>` (`-module` for another path):

| File | What it is |
|---|---|
| `go.mod` | requires the SDK at the tool's own version, and pins the build tool with it (`tool github.com/grodt-app/grodt/sdk/cmd/grodt-plugin`) |
| `grodt-plugin.yaml` | the manifest, YAML with comments: the id, a name and a description to change, version `0.1.0`, `apiVersion` 2, one navigation entry |
| `main.go` | `sdk.Serve` with one view, `home`: a heading and a text |
| `main_test.go` | reads the manifest with the core's reader, and every view with the core's strict view reader |
| `README.md` | install, development with a `go.work`, the checks, the release |
| `.gitignore` | `bin/`, `go.work`, the built binary |
| `.github/workflows/ci.yml`, `release.yml` | the checks on a pull request; the release on a tag `vX.Y.Z` |

From a checkout of `grodt`, run it in `sdk/` as `go run ./cmd/grodt-plugin new <id> -sdk vX.Y.Z`: a build of the
tool from a checkout has no version of its own, so `-sdk` gives the one the plugin requires. The tool then prints the
next steps: `go mod tidy`, the checks and `git init`.

**The API reference** is the SDK's doc comments: `go doc -all github.com/grodt-app/grodt/sdk` in the plugin's folder
gives every type, field and signature. This guide says how to use them. Money, quantities and prices are
`decimal.Decimal` from `github.com/shopspring/decimal`, at the version the SDK's `go.mod` requires (v1.6.0 for
`sdk/v1.0.0`).

**The checks**, all on your machine before you push, the same as CI's:

```sh
gofmt -l .                   # prints nothing
go vet ./...
go test ./...                # main_test.go reads every view as the core reads it
go tool grodt-plugin build . # bin/linux-arm64, bin/linux-amd64, bin/darwin-arm64
```

**Against an SDK that is not tagged yet**, or one you are changing, use a Go workspace that is never committed
(`go.work` is in `.gitignore`), so that `go.mod` never carries a `replace`:

```sh
cat > go.work <<'EOF'
go 1.27.5

use .

replace github.com/grodt-app/grodt/sdk => /path/to/grodt/sdk
EOF
```

`use /path/to/grodt/sdk` does not work in place of the `replace`: Go still looks for the tag.

With such a `go.work`, **do not run `go mod tidy` or `go get`**: both ignore the workspace and try to fetch the
untagged SDK. `go vet`, `go test` and the build tool work, with their checksums in `go.work.sum`. To import a module
the SDK already requires, such as `github.com/shopspring/decimal`, add it by hand at the version Go names in its
error: `go mod edit -require=github.com/shopspring/decimal@v1.6.0`. The folder has no `go.sum` until the SDK is tagged
and the release's step 2 (`GOWORK=off go mod tidy`) writes it; that is expected.

**Testing.** There is no fake `Call`: a handler's SDK calls need the core. So keep the logic in pure functions of plain
values, and test those:

- The template keeps each view a function of its request alone, in a map `views`, which `main_test.go` calls and
  reads with `ui.ReadView`, and checks against the manifest's views. When a view needs the owner's data, make the
  map's functions `func(*sdk.Call, sdk.ViewRequest) (sdk.View, error)`, register them as they are, and let each read
  through the `Call` and pass what it read to a pure function that builds the nodes; test that function, with its
  output read by `ui.ReadView`. A view that never uses its `Call`, such as a form, can be called with a nil `Call`.
- Read an action's results with `ui.ReadActionResult` (`json.Marshal` the result first), for the answers it gives
  before its first SDK call.
- A batch's operations cannot be read back from an `sdk.Batch`. Build the `sdk.NewTransaction` values and keys in a
  pure function, test it, and let the action only put them in a batch and commit it.
- The rest, an SDK call's answer and a batch the core refuses, you try in a development Grodt (below).

**To try it in a development Grodt**, copy the folder's `grodt-plugin.yaml` and `bin/` into a plugin folder named by
the id, and start the core with that plugin folder: `PLUGINS_DIR=/abs/path/plugins make dev` in a `grodt` checkout.
The core sees a new or changed folder within a few seconds, without a restart. Enable the plugin on the Plugins page.

## The manifest

`grodt-plugin.yaml` is the contract. It is YAML, so comments make it easier to read. The core reads it strictly:
unknown keys, keys in other capitals, a missing required key and a wrong type are refused, each with a message that
names the key, such as `navigation.notes.label: must not be empty`. **A refused manifest shows on the Plugins page**, as
the plugin's status `invalid` with the message, not in the server's console. The build tool reads it with the same
reader first, so `go tool grodt-plugin build .` refuses it with the same message.

A plugin built before `grodt-plugin.yaml` has `manifest.json` instead. The core reads that too, as YAML is a superset of
JSON, and prefers `grodt-plugin.yaml` when a folder holds both. So an older plugin keeps working; to update one, rename
its `manifest.json` to `grodt-plugin.yaml`, or leave it as it is.

Names that appear in addresses (the id, jobs, providers, market-data providers, collections, kinds, entries, views,
actions and destinations) match `^[a-z][a-z0-9-]{0,47}$`. Setting keys and indexed fields are camelCase:
`^[a-z][a-zA-Z0-9]{0,47}$`.

**Asks for confirmation.** A user enables a plugin once, confirming that they trust it. An update whose manifest
asks for more (a name under a key marked "yes" below that the enabling did not confirm) does not run for that user
until they confirm it again on the Plugins page; for an installation plugin, until a user does. A change of
anything else, such as a job's schedule, a label, a view or an asset class, asks for nothing.

| Key | Required | What it does | Asks for confirmation |
|---|---|---|---|
| `id` | yes | the plugin's id, and the name of its folder, which must be equal | – |
| `name` | yes | its name, on the Plugins page and on every frame of its views | no |
| `version` | yes | its version, such as `0.1.0`; a release tag is `v` plus it. A change restarts the process | no |
| `description` | yes | one sentence on the Plugins page | no |
| `apiVersion` | yes | the plugin-API major version: `2`. Checked before any other key | – |
| `minGrodtVersion` | no | the lowest Grodt version it runs on, as `X.Y.Z` without a `v`: an older core refuses the plugin, and a core whose own version is not a semantic version, such as a development build, accepts it. Left out: any Grodt | no |
| `privateNetwork` | no | asks to call addresses in the server's own network (other devices and services on it) with `sdk.HTTPClient()`; false when left out. See [Traps](#traps) | yes, once |
| `jobs` | no | its jobs, by name: `scope` (`system` or `owner`), `schedule` (five-field cron, left out: only when started), `timeZone` (IANA, UTC when left out), `timeout` (per call, such as `"60s"`, at most `"120s"`, 60 s when left out). See [Jobs](#jobs) | yes, each job |
| `providers` | no | the outside services it calls, by name, with `perMinute` and `perDay` (left out: no limit). See [Settings and limits](#settings-and-limits) | yes, each provider |
| `settings` | no | its settings, by key: `label`, `secret`, `required` and `perUser` (all false when left out). See [Settings and limits](#settings-and-limits) | yes, each setting |
| `marketDataProviders` | no | the market-data providers it implements, by id, each with its `name`. Makes it an installation plugin | yes, each provider |
| `collections` | no | its storage collections, by name: `shared` (false when left out) and `indexed`, at most 4 fields, each `"string"`, `"decimal"` or `"date"` | yes, each collection; not an indexed field or `shared` |
| `instrumentKinds` | no | the kinds it values, by kind: `valuation` (`"plugin"`, the only one), `panel` (the view of its Holding panel), `assetClass` (`stocks`, `bonds`, `cash` or `other`, `other` when left out) | yes, each kind; not its `panel` or `assetClass` |
| `transactionEntries` | no | its Add-transaction entries, by name: `label` (1 to 200 characters) and `view`, the first view of its flow | no |
| `accountPanel` | no | the view of its Account panel | no |
| `navigation` | no | its navigation entries, by name: `label` and `view` | no |
| `backupDestinations` | no | the backup destinations it implements, by id, each with its `name` (1 to 200 characters). Makes it an installation plugin | yes, each destination |

Only the five required keys are required; every other may be left out. No other key is allowed.

**An installation plugin** is one with `marketDataProviders` or `backupDestinations`. Any user enables it once, for
everyone, and every call to it is for no owner. Any other plugin is enabled by each user for themselves, and its calls
are for that user. Every user may call an installation plugin's routes, views and actions, and sees its navigation
entries, transaction entries and account panel. So do not mix
the two in one plugin: an installation plugin has no owner's ledger and no owner
collections, and its views, jobs and routes all run for no owner. It may not declare a `perUser` setting either: the
core refuses a manifest that does.

The manifest of `fixed`:

```yaml
# A plugin's manifest is grodt-plugin.yaml in its folder, YAML, so comments like this one are fine.
id: fixed
name: Fixed-rate notes
version: "0.1.0"
description: Fixed-rate notes bought at par, valued with their interest, which is paid each 31 December.
# The plugin API this manifest is for: 2 is every Grodt that supports the SDK's v2.
apiVersion: 2
jobs:
  interest: { scope: owner, schedule: "0 6 * * *", timeZone: Europe/Budapest }
  rates: { scope: system, schedule: "0 7 * * 1-5", timeout: "60s" }
providers:
  feed: { perMinute: 10, perDay: 500 }
settings:
  feedUrl: { label: "Address of the rates feed", required: true }
collections:
  purchases: { indexed: { date: date } }
  rates: { shared: true }
instrumentKinds:
  fixed-rate: { valuation: plugin, panel: panel, assetClass: bonds }
transactionEntries:
  buy: { label: Fixed-rate note, view: buy }
accountPanel: account
navigation:
  notes: { label: Notes, view: home }
```

The manifests of `demo-quotes` and `folder` are under [Market-data providers](#market-data-providers) and
[Backup destinations](#backup-destinations).

## How the core calls a plugin

A plugin's `main` calls `sdk.Serve` with a function that registers its handlers on the `sdk.Plugin`. Register a
handler for every view, action, job, kind, provider and destination the manifest names:

```go
// ExampleServe is the plugin's main.
func ExampleServe() {
    sdk.Serve(func(p *sdk.Plugin) {
        p.View("home", home)
        p.View("buy", buyView)
        p.Action("buy", buy)
        p.View("panel", holdingPanel)
        p.View("account", accountPanel)
        p.Job("interest", interest)
        p.Job("rates", fetchRates)
        p.InstrumentKind("fixed-rate", valueNotes)
        p.Route("summary", summary)
    })
}
```

`Serve` answers the core until the core stops the process; the process also exits by itself when the core's process
is gone. A binary run by hand only says that the core starts it.

**Each handler gets an `*sdk.Call`**, one call from the core:

- It is a `context.Context`, done when the call times out or is cancelled. Pass it to every outside request
  (`http.NewRequestWithContext(c, ...)`), and check `c.Err()` in every loop that may run long. See
  [Traps](#traps).
- Its methods call back into the core, for this plugin and this call's owner only. They work only while the call
  runs: from a goroutine that outlives it, the core refuses them with "SDK call outside an active core call".
- `Call.Owner` returns the owner's id, or `""` in a call for no owner: an installation plugin's, and a system job's.
  A call for no owner has no ledger and no owner collections; those calls return an error.
- A handler's error is shown to the user, in the frame or on the Data and jobs page. Never put a secret in it.

**How long the core waits**, per call:

| Call | Waits |
|---|---|
| a view, including a live form's | 5 s |
| an action, a route, a market-data search | 10 s |
| a valuation | 5 s |
| a job's call | the job's `timeout`: 60 s, at most 120 s |
| a backup destination's `Put` and `Get` | 10 minutes |
| a backup destination's `List` and `Delete` | 60 s |
| each SDK call back into the core | 10 s |

A call past its time fails. Its context is done, and the core has stopped waiting: what the handler does after that
is lost, and its SDK calls are refused once the call has ended.

## Places

A place is where the web app draws a plugin's view. Every view is drawn inline, in a frame that names the plugin,
with its nodes drawn by the core's own components; it is not an iframe. A view's buttons and rows open other views of
the plugin in the same frame, with Back. On a navigation tab, a page names the views behind it: breadcrumbs on a wide
screen, and Back with the previous view's title on a phone. Start each view with a `PageHeader` whose title names it;
a view without one is named by the tab's label. If the plugin is down, slow or answers an error, the frame says so with
Retry, and the rest of the screen works.

| Place | Manifest | The view is called with (`ViewRequest.Params`) |
|---|---|---|
| Navigation entry: a tab after Home and before Settings, opening `/plugins/<id>/<entry>`, headed by its label | `navigation.<entry>` with `label` and `view` | nothing |
| Add-transaction entry: beside the core's types in Add transaction; choosing it shows the flow in place of the form | `transactionEntries.<entry>` with `label` and `view` | `accountId`, the account Add transaction was opened from; `portfolioId` when it was opened for a portfolio |
| Holding panel: on the Holding screen of every instrument of the kind, under its value | `instrumentKinds.<kind>.panel` | `instrumentId`, and the screen's scope when it has one: `accountId`, `portfolioId` or `brokerageId` |
| Account panel: on the Account screen of every account of the user, under its figures | `accountPanel` | `accountId` |

An Account panel with no nodes (`sdk.View{}`) is not drawn at all, frame included. So a plugin shows nothing on an
account it has nothing to say about:

```go
// accountPanel is the Account panel: what the account holds of notes, and nothing at all on any other account.
func accountPanel(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
    today, err := c.Today()
    if err != nil || today == "" {
        return sdk.View{}, err
    }
    positions, err := c.Positions(today)
    if err != nil {
        return sdk.View{}, err
    }
    total := map[string]decimal.Decimal{} // by currency
    for _, p := range positions {
        if p.AccountID == req.Params["accountId"] {
            total[p.Currency] = total[p.Currency].Add(p.Quantity)
        }
    }
    if len(total) == 0 {
        return sdk.View{}, nil // no nodes: the core draws nothing, not even the frame
    }
    var nodes []sdk.Element
    for _, currency := range slices.Sorted(maps.Keys(total)) {
        nodes = append(nodes, sdk.Total{Label: sdk.W("Notes at par"),
            Value: sdk.Words{sdk.MoneyValue(total[currency], currency)}})
    }
    return sdk.View{Nodes: nodes}, nil
}
```

The places are listed for the users who enabled the plugin, and, for an installation plugin, for every user.

## Views

A view is a handler registered with `Plugin.View`: `func(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error)`. It
answers `sdk.View{Nodes}`: a list of nodes, in order. Each node is a PiggyBank component with props, drawn in order.
`ViewRequest.Params` are its place's or its target's parameters. `ViewRequest.Values` are the values of its fields
when a live form calls it again (below).

On the plugin's own tab the plugin owns the page. Its first node may be a `sdk.PageHeader`. In panels and in Add
transaction, the view is drawn inside the frame naming the plugin.

**Words.** A prop of kind `words` takes `sdk.Words`, a list of parts. `sdk.W("text")` is one part of words.
`sdk.Words{sdk.TextValue("Tax "), sdk.MoneyValue(tax, "HUF")}` joins words and a value. The other builders are
`sdk.DateValue`, `sdk.RatioValue` and `sdk.NumberValue`. A plugin never formats an amount, a date or a ratio itself.
The core writes each value in the user's format, as it writes its own screens. `sdk.MoneyValue` rounds its amount to
the currency's minor unit, as `sdk.RoundCash` does. A decimal in a view has at most 8 decimals (round a ratio or a
number yourself), and is a JSON string, as `decimal.Decimal` writes it (never set
`decimal.MarshalJSONWithoutQuotes`).

**Components.** There is a typed builder for every component open to plugins. The table below lists them and their
props. `sdk.Section`, `sdk.List` with `sdk.ListItem` and `sdk.Heading` are some of them. For a component newer than
your SDK, use `sdk.Node{Type, Props}`. It builds the same node. Raise `minGrodtVersion` when you use one, so an older
core refuses the plugin before it draws.

**Targets.** A prop of kind `target` leads to one of `sdk.ViewTarget(view, params)` and
`sdk.ActionTarget(action, params)`. `params` is a `map[string]string`, nil for none. The view or action gets it as
its `Params`. `.InSheet(title)` opens a view in a sheet. `.Confirm(title, line, label)` asks before an action.
`Menu`, `InfoPopover` and `Reveal` open and close by themselves. Their contents travel in the tree.

**No styles.** Give only the variants a component opens, such as `tone` and `variant`. Never a class, a style or a
raw value. The core reads every view strictly (`sdk/ui`'s `ui.ReadView`, also for your tests, as the template's
`main_test.go` does): exact keys, no unknown keys, a known component. It refuses a view naming the path, such as
`nodes.0.type: unknown component "Pill"`. The caps the SDK exports still hold: `sdk.MaxText` (2,000 characters in a
message), `sdk.MaxLabel` (200 in any other text) and `sdk.MaxParams` and `sdk.MaxParam` (20 parameters, each at most
500 characters).

A tab's view of `fixed`, with a header, a section and a list:

```go
// overview is the plugin's tab: a header whose button opens the purchase in a sheet, and a section listing a note held.
func overview(_ *sdk.Call, _ sdk.ViewRequest) (sdk.View, error) {
    tax := decimal.NewFromInt(48364)
    return sdk.View{Nodes: []sdk.Element{
        sdk.PageHeader{Title: sdk.W("Fixed-rate notes"), Action: sdk.IconButton{Icon: "plus", Label: sdk.W("Buy a note"), OnPress: sdk.ViewTarget("buy", nil).InSheet("Buy a note")}},
        sdk.Section{Title: sdk.W("Held"), Badge: sdk.Badge{Children: sdk.W("Today")}, Children: []sdk.Element{
            sdk.List{Items: []sdk.ListItem{{
                Title: sdk.W("Note 2026"),
                Value: sdk.Stack{Children: []sdk.Element{
                    sdk.Text{Children: sdk.W("At par")},
                    sdk.Text{Children: sdk.Words{sdk.TextValue("Tax "), sdk.MoneyValue(tax, "HUF")}},
                }},
            }}},
        }},
    }}, nil
}
```

<!-- components: generated by make components; do not edit -->
| Component | Props |
|---|---|
| `sdk.AccountField` | `DefaultValue` (string), `Label` (words required), `Name` (string required), `Required` (bool); a form field |
| `sdk.AmountField` | `DefaultValue` (string), `Label` (words required), `Name` (string required), `Required` (bool); a form field |
| `sdk.Avatar` | `Empty` (bool), `Name` (words), `Size` (enum) |
| `sdk.Badge` | `Children` (words required), `Stale` (bool) |
| `sdk.Button` | `Children` (words required), `Disabled` (bool), `OnPress` (target), `Variant` (enum), `Wide` (bool) |
| `sdk.Card` | `Children` (nodes), `Padded` (bool) |
| `sdk.Columns` | `Children` (nodes) |
| `sdk.DateField` | `DefaultValue` (string), `Label` (words required), `Max` (string), `Name` (string required), `Required` (bool); a form field |
| `sdk.FieldGroup` | `Children` (nodes), `Note` (words), `Title` (words required) |
| `sdk.Figure` | `Figure` (item required), `Size` (enum) |
| `sdk.Form` | `Children` (nodes), `Label` (words), `OnChange` (bool), `OnSubmit` (target) |
| `sdk.Group` | `Children` (nodes), `Note` (words), `Title` (words) |
| `sdk.GroupRow` | `Avatar` (node), `Hint` (words), `Label` (words required), `OnPress` (target), `Value` (words) |
| `sdk.Heading` | `Children` (words required), `Level` (enum required), `Tone` (enum), `Truncate` (bool), `Variant` (enum) |
| `sdk.Hero` | `Badge` (node), `Children` (nodes), `Label` (words required), `Value` (words required) |
| `sdk.Icon` | `Label` (words), `Name` (icon required), `Size` (enum) |
| `sdk.IconButton` | `Icon` (icon required), `Label` (words required), `OnPress` (target), `Tone` (enum) |
| `sdk.InfoPopover` | `Children` (nodes), `Chip` (words), `Icon` (icon), `Label` (words required), `Title` (words required) |
| `sdk.Inline` | `Align` (enum), `Children` (nodes), `Even` (bool), `Gap` (enum), `Justify` (enum), `Wrap` (bool) |
| `sdk.List` | `Items` (items required) |
| `sdk.Menu` | `Icon` (icon), `Items` (items required), `Label` (words), `Title` (words) |
| `sdk.MoneyField` | `DefaultValue` (string), `Hint` (words), `Label` (words required), `Name` (string required), `Required` (bool); a form field |
| `sdk.Notice` | `Children` (words required), `Tone` (enum) |
| `sdk.PageHeader` | `Action` (node), `Chip` (node), `Line` (words), `Menu` (items), `Title` (words required) |
| `sdk.PortfolioField` | `DefaultValue` (string), `Label` (words required), `Name` (string required), `Required` (bool); a form field |
| `sdk.RadioList` | `Legend` (words required), `Name` (string required), `Options` (options required), `Required` (bool), `Value` (string); a form field |
| `sdk.Reveal` | `Children` (nodes), `Label` (words required) |
| `sdk.Section` | `Actions` (nodes), `Badge` (node), `Children` (nodes), `EmptyLine` (words), `Framed` (bool), `Label` (words), `State` (enum), `Title` (words) |
| `sdk.SegmentedControl` | `Fill` (bool), `Legend` (words required), `Name` (string required), `Options` (options required), `Value` (string required); a form field |
| `sdk.SelectField` | `DefaultValue` (string), `Hint` (words), `Label` (words required), `Name` (string required), `Options` (options required), `Required` (bool); a form field |
| `sdk.Stack` | `Align` (enum), `Children` (nodes), `Gap` (enum) |
| `sdk.Submit` | `Children` (words required), `Danger` (bool) |
| `sdk.SumList` | `Note` (words), `Result` (item required), `Rows` (items required) |
| `sdk.Switch` | `Checked` (bool), `Label` (words required), `Name` (string required); a form field |
| `sdk.Text` | `Children` (words required), `Inline` (bool), `PreserveLines` (bool), `Tone` (enum), `Truncate` (bool), `Variant` (enum) |
| `sdk.TextField` | `DefaultValue` (string), `Hint` (words), `Label` (words required), `Name` (string required), `Required` (bool); a form field |
| `sdk.Tile` | `Icon` (icon), `Size` (enum), `Text` (words) |
| `sdk.Total` | `Label` (words required), `Value` (words) |
<!-- end components -->

## Forms, actions and flows

**A form** is a `sdk.Form` node: `sdk.Form{OnSubmit, OnChange (true: live), Children}`. `OnSubmit` is its target, such
as `sdk.ActionTarget("buy", nil)`. The action it runs gets the values of every field below it.

Field nodes sit anywhere below the form (in its `Children`, in a `sdk.FieldGroup` to group them, or deeper):
`sdk.TextField`, `sdk.MoneyField` and `sdk.AmountField` for decimals, `sdk.DateField`, `sdk.SelectField`,
`sdk.AccountField`, `sdk.PortfolioField`, `sdk.RadioList`, `sdk.SegmentedControl` and `sdk.Switch`. The form's button
is `sdk.Submit{Children: sdk.W("Buy")}` inside the form.

Each field has a `Name`, which its value is sent under, and a label (some have a `Legend`). A field's name is unique
in its form. `Required: true`, where a field has it, asks for a value before the web app sends. A starting value is
`DefaultValue`, or `Value` where the field has that instead.

| Field | The user | The plugin receives |
|---|---|---|
| `sdk.TextField` | types words | the text, at most 500 characters |
| `sdk.MoneyField` | types a number in their own number format | an exact decimal string, such as `"1234.5"`, at most 8 decimals |
| `sdk.AmountField` | types a number in their own number format, as the form's headline | an exact decimal string, such as `"1234.5"`, at most 8 decimals |
| `sdk.DateField` | picks a date; without a starting value it starts empty | `YYYY-MM-DD` |
| `sdk.SelectField`, `sdk.RadioList`, `sdk.SegmentedControl` | picks one of its `Options` (1 to 200, each `{Value, Label}`, each value once) | the option's value |
| `sdk.AccountField` | picks one of their own accounts, as the core's forms offer them | the account's id |
| `sdk.PortfolioField` | picks one of their own portfolios, or none; hidden while they have none | the portfolio's id, or nothing for none |
| `sdk.Switch` | turns it on or off | its state as a value |

A form that takes an amount leads with one `sdk.AmountField`, then puts the other fields in a `sdk.Group`, where each
field is drawn as a row (a `sdk.RadioList` and a `sdk.SegmentedControl` keep their own look). A `sdk.DateField` is a
row in a `Group`, and a row in a group of its own outside one; without a starting value it reads "Choose a date" until
the user picks one. A plugin that uses `sdk.AmountField`
sets `minGrodtVersion` to `0.22.0` in its manifest, as an older Grodt refuses the view.

- A field left empty, or whose text is not a value of its type, is **not in the values at all**. Read each with a
  check, never assume it is there.
- **Never list the user's accounts or portfolios yourself**: use an account or portfolio field. The core fills it,
  and starts it on its `DefaultValue` when that is the user's own, else on the account (portfolio) the flow was opened
  from, else on the user's first account (no portfolio), as in a navigation entry, which is opened from none.
- **Names are checked.** An account field's name is `accountId` or ends in `AccountId`, such as `fromAccountId`; a
  portfolio field's is `portfolioId` or ends in `PortfolioId`; no other field may have such a name. Before the plugin
  is called, the core refuses a view or an action whose value or parameter under such a name is not the id of one of
  the caller's own accounts (portfolios). So a plugin can trust those ids, and must not use such names for anything
  else.
- **A live form** (`OnChange: true`) calls its own view again 400 ms after the user stops typing, with the values of
  every field of the form, account and portfolio fields included, in `ViewRequest.Values`, and shows the view it
  answers in place, the typed text and the focus kept. Its `Params` are those it was first opened with. Use it for a
  quote or a search. It calls the view, not an action, because a view never writes. The web app keeps a node on screen
  by its type and how many nodes of that type come before it: a total or a text that appears above the form leaves the
  form as it is, but a second form put before it would not. Keep the form's fields and their names the same from call
  to call.

The purchase of `fixed`, a live form that shows the yearly interest as the user types:

```go
// buyView is the purchase: a live form, which shows the yearly interest as the user types.
func buyView(_ *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
    form := sdk.Form{
        OnChange: true,
        OnSubmit: sdk.ActionTarget("buy", nil),
        Children: []sdk.Element{
            sdk.AccountField{Name: "accountId", Label: sdk.W("Account")},
            sdk.PortfolioField{Name: "portfolioId", Label: sdk.W("Portfolio")},
            sdk.TextField{Name: "symbol", Label: sdk.W("Note's code"), Required: true},
            sdk.SelectField{Name: "currency", Label: sdk.W("Currency"),
                Options: []sdk.Option{{Value: "EUR", Label: "Euro"}, {Value: "HUF", Label: "Forint"}}},
            sdk.MoneyField{Name: "amount", Label: sdk.W("Amount paid"), Required: true},
            sdk.MoneyField{Name: "rate", Label: sdk.W("Yearly rate, %"), Required: true},
            sdk.DateField{Name: "date", Label: sdk.W("Bought on")},
            sdk.Submit{Children: sdk.W("Buy")},
        },
    }
    nodes := []sdk.Element{sdk.Heading{Level: 2, Children: sdk.W("Buy a note")}}
    if amount, rate, ok := amountAndRate(req.Values); ok {
        yearly := amount.Mul(rate).Div(decimal.NewFromInt(100)).Round(2)
        nodes = append(nodes, sdk.Total{Label: sdk.W("Interest a year"),
            Value: sdk.Words{sdk.MoneyValue(yearly, req.Values["currency"])}})
    }
    return sdk.View{Nodes: append(nodes, form)}, nil
}
```

```go
// amountAndRate reads the form's amount and rate, which the web app sends as exact decimal strings, and says whether
// both are there and above zero. A field left empty is not in the values at all.
func amountAndRate(values map[string]string) (amount, rate decimal.Decimal, ok bool) {
    amount, err1 := decimal.NewFromString(values["amount"])
    rate, err2 := decimal.NewFromString(values["rate"])
    ok = err1 == nil && err2 == nil && amount.IsPositive() && rate.IsPositive() && values["currency"] != ""
    return amount, rate, ok
}
```

**An action** is a handler registered with `Plugin.Action`: `func(c *sdk.Call, req sdk.ActionRequest)
(sdk.ActionResult, error)`. It may write. `ActionRequest` has the target's `Params` and the view's `Values` (each a
`map[string]string`), and the `FlowKey` (a `*string`). Its result says what the frame does next:

| Result | The frame |
|---|---|
| `sdk.CloseResult{}` | closes the flow: the Add-transaction dialog closes, a panel or a navigation screen goes back to its first view, loaded again. The screens behind refresh, so that what the action wrote shows at once |
| `sdk.MessageResult{Text}` | shows the text (at most 2,000 characters) under the view, which stays |
| `sdk.FieldErrorsResult{Fields}` | shows each error (at most 200 characters) beside the field it names; the typed values stay |
| `sdk.ViewResult{View, Params}` | opens that view in the frame, with Back |
| `sdk.RefreshResult{}` | shows the view again as it now answers, its fields as they start, and refreshes the screens behind |

A field error's key is the `Name` of a field of the view it was run from (1 to 20 of them, each at most 200
characters); name a field the view has. Answer a refusal the user can mend as a message or field errors, not as an
error. The web app cannot tell whether an
action wrote: answer `close` or `refresh` when it did.

**A flow** is the views a plugin shows one after another in its frame, from an entry until an action closes it. The
web app makes a new random **flow key** each time a flow is opened, and sends it with each of its actions; after a
`close` or `refresh` in a frame that stays open, such as a panel, it makes a new one. Build the keys of the batch an
action commits from it: a double click, or a retry, in one flow writes once; the same purchase made in two flows
writes twice. It is 1 to 64 letters, digits, `-` or `_`, so that it fits in a batch key (255 bytes) with your own
prefix. It is nil when the caller sent none, such as a client other than the web app; refuse to write then.

The action of `fixed`'s purchase:

```go
// purchase is what the plugin keeps about a buy, in its collection purchases, under the buy's creation key, where
// each lot of the buy finds it (Lot.Key).
type purchase struct {
    Rate decimal.Decimal `json:"rate"` // yearly, in percent
    Date string          `json:"date"` // an indexed field of the collection: YYYY-MM-DD
}
```

```go
// buy commits the purchase: the instrument, then one batch with the buy and its purchase document.
func buy(c *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
    v := req.Values
    amount, rate, ok := amountAndRate(v)
    switch {
    case !ok:
        return sdk.FieldErrorsResult{Fields: map[string]string{"amount": "Enter an amount and a rate above zero."}}, nil
    case v["symbol"] == "" || v["date"] == "":
        return sdk.FieldErrorsResult{Fields: map[string]string{"symbol": "Enter the note's code and the date."}}, nil
    case req.FlowKey == nil:
        return sdk.MessageResult{Text: "Open the purchase again from its entry."}, nil
    }
    id, err := c.CreateInstrument(sdk.NewInstrument{Kind: "fixed-rate", Symbol: v["symbol"],
        Currency: v["currency"], Name: "Fixed-rate note " + v["symbol"]})
    if err != nil {
        return nil, err
    }
    key := "buy/" + *req.FlowKey // a second click in this flow is a duplicate; another flow buys again
    price := decimal.NewFromInt(1)
    b := &sdk.Batch{}
    b.CreateTransaction(key, sdk.NewTransaction{
        Type: "buy", AccountID: v["accountId"], PortfolioID: v["portfolioId"], Date: v["date"],
        InstrumentID: id, Quantity: &amount, Price: &price,
        Amount:     &sdk.Money{Amount: amount, Currency: v["currency"]}, // a plugin-valued kind gives its amount
        Settlement: "cash",
    })
    b.PutDocument("purchases", key, purchase{Rate: rate, Date: v["date"]})
    if _, err := c.Commit(b); err != nil {
        var refused *sdk.Refusal
        if errors.As(err, &refused) && refused.Code == "insufficient_cash" {
            return sdk.FieldErrorsResult{Fields: map[string]string{"amount": "The account's cash is too low on that day."}}, nil
        } else if errors.As(err, &refused) {
            return sdk.MessageResult{Text: refused.Reason}, nil
        }
        return nil, err
    }
    if _, _, err := c.Jobs().Enqueue("interest", nil); err != nil { // post a back-dated note's interest now
        return nil, err
    }
    return sdk.CloseResult{}, nil
}
```

## The ledger: rows, the batch and converge

A plugin writes the owner's ledger only through the core, and every write is checked by the same rules and guards as
the user's own.

The ledger's messages — a transaction, a position, an account's figures, the operations of a batch — are defined in
`sdk/wire`, with the protocol's requests and answers; package `sdk` aliases the ones your code names, so
`sdk.NewTransaction` is `wire.NewTransaction`.

**A transaction** (`sdk.NewTransaction`):

- `Type` is `deposit`, `withdrawal`, `fee`, `income`, `buy` or `sell`. A plugin writes no transfer.
- **Amounts are never negative.** The type carries the direction: a withdrawal of €100 has the amount 100. So do a
  fee and a sale.
- `Date` is `YYYY-MM-DD`, never after the owner's today in their time zone (`Call.Today`, `""` while they have none).
- A buy or a sell has an instrument, a `Quantity` and a `Price`. Its `Amount` is computed from them when nil, except
  for a kind valued by its plugin, whose amount must be given: it is the cash paid or received.
- Any other type has an `Amount` and no quantity, price or fees; an income may name an instrument.
- An amount is an `sdk.Money{Amount, Currency}`, above zero (zero is allowed for a buy or a sell). A buy's or a sell's
  is in its instrument's currency; any other in a currency of `sdk.Currencies`, in which the account then
  holds cash: an account holds cash in several currencies. The core stores the amount exactly as given, so round it
  with `sdk.RoundCash` to its currency's minor unit yourself, as the core rounds the figures it shows.
- `Note` is deprecated: Grodt keeps no notes since v0.22.0, and ignores one sent.
- The fields are `Type`, `AccountID`, `PortfolioID` (`""` for none), `Date`, `InstrumentID` (`""` for none),
  `Quantity`, `Price`, `Fees` (each a `*decimal.Decimal`, nil for none), `Amount` (a `*sdk.Money`) and
  `Settlement`.
- `Settlement` is `cash` (the cash of the account moves) or `external` (paid from or to outside). An income, a buy and a
  sell must say which. A deposit, a withdrawal and a fee are always `cash`: leave it `""` or say `"cash"`; `"external"`
  is refused.
- **The guards:** no position's quantity, and no cash of one account, portfolio and currency, may be below zero at
  the end of any day. Put what brings cash or units in before what takes them out.
- **Source.** Every transaction records who wrote it, its source: `"user"`, or the id of the plugin. The API answers it
  as `source`. A plugin's **own transactions** are those whose source is itself: the only ones it can list
  (`Call.OwnTransactions`), update or delete. When the owner edits one, it is **user-modified**
  (`Transaction.UserModified`), and the plugin can no longer update or delete it.

**The batch** (`sdk.Batch`, used as `b := &sdk.Batch{}`) is writes the core runs in one database transaction, in their
order, all or none, at most 1,000, and at most `sdk.MaxBatchBytes` (4,000,000 bytes) of JSON. Each transaction write takes the operation's key first:

| Method | Arguments |
|---|---|
| `Batch.CreateTransaction` | `(key, t sdk.NewTransaction)` |
| `Batch.UpdateTransaction` | `(key, id, t sdk.NewTransaction)`: the whole row as it should be |
| `Batch.DeleteTransaction` | `(key, id)` |
| `Batch.PutDocument` | `(collection, documentKey, doc)`: `doc` is marshalled to a JSON object |
| `Batch.DeleteDocument` | `(collection, documentKey)` |

Send it with `Call.Commit(b)`, which returns `([]sdk.Result, error)`. Nothing is held open while
the plugin works, as the whole batch is sent at once.

Each transaction write has a **key**, 1 to 255 bytes, each used once in a batch, which makes it safe to send again:

- **A create's key is its transaction's** creation key. While the plugin has a row of the owner with that key, edited
  or not, the create is a duplicate and writes nothing. Once the plugin deletes the row, the key is free. Once the
  **owner** deletes it, it stays deleted: a create under that key writes nothing, ever, and answers `DeletedByOwner`.
  Only the owner brings it back, by recording it themselves. Make the key from what the row stands for, such as
  `coupon/<account>/<series>/<period end>/<portfolio>`, or from the flow key for a user's purchase.
- **Any other transaction write's key** is kept by the core once written: the same operation sent again is a duplicate,
  and another operation under it is refused (`key_reused`). Make it from what the operation starts from, such as
  `update/<id>/<updatedAt as read>`. It is kept until it has not been sent for 90 days; then it is free, and the same
  operation is written again.
- **A document write has no key**, as `Documents.Put` has none: it is idempotent by nature, so a batch sent again puts
  the document again, the last write winning.

`Call.Commit` returns **a result per operation**, in order (`sdk.Result`): `Duplicate` when its key said it was done
already, so it wrote nothing; `DeletedByOwner`, for a create the owner deleted; and `Transaction`, the row it wrote,
or for a duplicate create the row that has its key. Or it returns a `*sdk.Refusal` (`errors.As`): the batch wrote
nothing, and `Operation` (the index), `Key`, `Code`, `Reason` (a sentence) and `Fields` (a `map[string]string`, each
field of the transaction that broke a rule by its JSON path, such as `amount.amount`, with why) say why. The codes: `invalid`, `insufficient_cash`,
`insufficient_quantity`, `not_found`, `not_own`, `user_modified`, `key_reused`, `no_owner`, `no_time_zone`, `storage`,
`too_many`. Any other error means the batch did not reach the core, or the core failed: nothing was written either.

**Reading the owner's ledger**, in a call with an owner:

| Call | Answers |
|---|---|
| `Call.Today` | the owner's today, `YYYY-MM-DD`, or `""` while they have no time zone |
| `Call.OwnTransactions` | the plugin's own rows, by account, instrument and dates, newest first, each with its `Key` and `UserModified` |
| `Call.Positions` | the owner's positions with units at the end of a date, in the kinds the plugin owns, each with its open lots, every lot with the creation key of its buy when this plugin's batch created it. They come from the replay of the whole ledger, so the owner's own buys, sales and transfers count |
| `Call.HeldInstruments` | every instrument of the plugin's kinds the owner ever held, sold ones too, with `FirstHeld` and `LastHeld` |
| `Call.AccountFigures` | any account's figures on 1 to 10 dates in one currency: value, cash, and every holding of every kind with its value and cost, as the Account screen has them; `Partial` and `LeftOut` say what is missing |
| `Call.PaidInAndWithdrawn` | any account's rows paid in and withdrawn between two dates, whoever wrote them, each in one currency at its day's rate, as the Account screen's "Paid in" and "Withdrawn" add them up |

- Read the owner's holdings of your kinds with `Call.Positions`, never from your own rows: the owner buys, sells and
  transfers in the core's forms too.
- Keep what you know about a purchase in a document under the creation key of its buy, in the same batch. Each lot
  carries that key (`Lot.Key`), wherever a transfer moves it; it is `""` for a buy the owner recorded.
- Read a whole account with `Call.AccountFigures`, never by summing positions yourself. Show its `LeftOut` sentences
  as they are: they are written for the owner, in their locale.
- Another user's account is not found: `errors.Is(err, sdk.ErrNotFound)`.

**Converge.** A plugin that posts rows for the owner, such as interest, coupons or redemptions, never patches them. It
computes every row that should be there, each with a stable key, and `Call.Converge(prefix, expected)` makes its own
rows under that key prefix match: it creates the missing, updates those that differ, and deletes those no longer
expected. Running it again writes nothing.

- A row the owner edited is left as it is (`Converged.Edited`); one the owner deleted stays deleted
  (`Converged.DeletedByOwner`).
- A row dated after the owner's today is not written yet (`Converged.NotYet`).
- A write the core refuses, such as a guard, is left undone and reported in `Converged.Refused`, to be tried again by
  the next run.
- Its prefix keeps the plugin's other rows, such as the buys its forms write, out of reach. It never touches a row
  another source wrote.
- `Converged.Summary` is the job's summary.

The owner job of `fixed`, which converges the interest of every note the owner held at each year end:

```go
// interest is an owner job: it converges the interest rows, one income per position and year end.
func interest(c *sdk.Call, _, _ json.RawMessage) (sdk.JobResult, error) {
    today, err := c.Today()
    if err != nil {
        return sdk.JobResult{}, err
    }
    if today == "" {
        return sdk.NotReady(time.Now().Add(24*time.Hour), "The owner has no time zone yet."), nil
    }
    held, err := c.HeldInstruments() // sold ones too, so that their past interest stays
    if err != nil {
        return sdk.JobResult{}, err
    }
    terms, err := purchases(c)
    if err != nil {
        return sdk.JobResult{}, err
    }
    var expected []sdk.Expected
    asked := map[string][]sdk.OpenPosition{} // Call.Positions by date
    for _, h := range held {
        last := today
        if h.LastHeld != "" {
            last = min(h.LastHeld, today)
        }
        for year := h.FirstHeld[:4]; year <= last[:4]; year = next(year) {
            if err := c.Err(); err != nil { // the call timed out: stop, and fail it
                return sdk.JobResult{}, err
            }
            end := year + "-12-31"
            if end > last {
                break
            }
            if _, ok := asked[end]; !ok {
                if asked[end], err = c.Positions(end); err != nil {
                    return sdk.JobResult{}, err
                }
            }
            for _, p := range asked[end] {
                if p.InstrumentID != h.InstrumentID {
                    continue
                }
                due := decimal.Zero
                for _, lot := range p.Lots {
                    if t, ok := terms[lot.Key]; ok { // the year's interest, from the day it was bought in that year
                        due = due.Add(lot.QuantityAt(end).Mul(accrued(t.Rate, lot.Opened, end)))
                    }
                }
                if due = due.Round(2); due.IsPositive() {
                    expected = append(expected, sdk.Expected{
                        Key: "interest/" + p.AccountID + "/" + p.InstrumentID + "/" + end + "/" + p.PortfolioID,
                        Transaction: sdk.NewTransaction{Type: "income", AccountID: p.AccountID,
                            PortfolioID: p.PortfolioID, Date: end, InstrumentID: p.InstrumentID,
                            Amount: &sdk.Money{Amount: due, Currency: p.Currency}, Settlement: "cash"},
                    })
                }
            }
        }
    }
    done, err := c.Converge("interest/", expected)
    if err != nil {
        return sdk.JobResult{}, err
    }
    return sdk.Done(done.Summary()), nil
}
```

```go
// next is the year after year, both YYYY.
func next(year string) string {
    t, _ := time.Parse("2006", year)
    return t.AddDate(1, 0, 0).Format("2006")
}
```

**Creating instruments.** `Call.CreateInstrument` creates an instrument of a kind the plugin owns, or returns the
existing one of the same kind, symbol, exchange and currency. Instruments are shared by every user; in a call for an
owner, that owner sees it from then on.

## Storage

A plugin keeps its own data as **documents** in **collections** its manifest declares. There is no database, no SQL,
no join and no migration: a plugin versions its own documents, such as with a field `"v"` of its own.

- `Call.Collection(name)` returns the collection's `sdk.Documents`: the owner's documents, or the shared ones when the
  manifest marks it `shared`.
- **An owner collection** (the default) keeps each owner's documents apart. A call for no owner cannot use it.
- **A shared collection** has one set of documents for the whole installation, which belong to no owner: every call of
  the plugin reads it, and only a call of one of its **system jobs** writes it. Use it for a catalogue or published
  prices that every user reads.
- A document is a JSON object of at most 256 KB under a key of 1 to 256 bytes. `Documents.Put` replaces it,
  `Documents.Get` reads it, `Documents.Delete` deletes it.
- **Indexed fields** (at most 4 a collection) are what a query filters and orders by. Every document put must hold
  each at its top level, as its type: a string; a decimal, as a string such as `"12.50"` (`decimal.Decimal` writes it
  so) or a number; a date, as `YYYY-MM-DD`.
- `Documents.Query` takes an `sdk.Query`: filters `sdk.Eq`, `sdk.Lt`, `sdk.Lte`, `sdk.Gt` and `sdk.Gte` on indexed
  fields (at most 8; two on one field make a range), `OrderBy` one indexed field then the key (or the key alone),
  `Desc`, and pages of `Limit` (1 to 1,000, 100 when 0) with `Cursor`, the `Next` of the page before.
- `Documents.Count` counts what filters find, such as for a badge or a summary line.
- Decimals come back exactly as they were sent: read them into `decimal.Decimal`, never a float.
- Write documents together with ledger rows in one batch (`Batch.PutDocument`), so that both are written or neither.

Reading every purchase of the owner, page by page:

```go
// purchases returns every purchase document of the owner, by its key.
func purchases(c *sdk.Call) (map[string]purchase, error) {
    out := map[string]purchase{}
    q := sdk.Query{Limit: 1000}
    for {
        page, err := c.Collection("purchases").Query(q)
        if err != nil {
            return nil, err
        }
        for _, d := range page.Documents {
            var p purchase
            if err := d.Decode(&p); err != nil {
                return nil, err
            }
            out[d.Key] = p
        }
        if page.Next == "" {
            return out, nil
        }
        q.Cursor = page.Next
    }
}
```

## Jobs

A job is background work the manifest declares, under `jobs`. Register its handler with `Plugin.Job`.

- **A system job** has no owner. It is the only writer of shared collections.
- **An owner job** runs for one owner at a time: on its schedule, once for each owner who enabled the plugin.
- `schedule` is five-field cron, such as `"0 6 * * *"`, in `timeZone`. Without one the job runs only when started:
  by "Run now" on the Data and jobs page, or by `Jobs.Enqueue` from the plugin (`Call.Jobs`), with arguments the run's
  calls get as `args`.
- A server that was down runs each job once when it comes back, not once per missed slot.

**A job is called in short pieces.** Each call does one item and answers:

| Answer | Meaning | The core |
|---|---|---|
| `sdk.Done(summary)` | finished | shows the summary on the Data and jobs page |
| `sdk.Continue(cursor, after)` | did a piece; more remains | calls again after `after`, with `cursor` as JSON |
| `sdk.NotReady(retryAt, reason)` | nothing new yet, or a limit is reached | calls again at `retryAt` with the same cursor; shows the run as waiting, not failed |
| an error, a timeout, a crash | the call failed | retries with the same cursor after 1, 5, 15 and 60 minutes; after the fifth failure the run fails |

- Do one item per call, and answer `Continue`. A call stays short, its progress survives a crash, and a slow provider
  needs no sleep.
- "Nothing new yet" is `NotReady`: never an error, never a sleep.
- The cursor is `null` on a run's first call.
- A run takes at most 500 calls.
- **Assume every call may run twice**: the scheduler runs a job at least once, not exactly once, and a call that
  finished before the server died is made again at the next start. Write by key: a batch's keys, a document's key,
  converge.
- While a required setting is unset, the plugin needs setup, and its jobs are not called: they wait an hour, as not
  ready.

The system job of `fixed`, which reads the published rates one page per call into its shared collection:

```go
// rate is a published rate of a note, as the shared collection rates keeps it, under the note's code.
type rate struct {
    Symbol string          `json:"symbol"`
    Rate   decimal.Decimal `json:"rate"`
    Date   string          `json:"date"`
}
```

```go
// fetchRates is a system job: it reads the published rates one page per call, into the shared collection rates.
func fetchRates(c *sdk.Call, cursor, _ json.RawMessage) (sdk.JobResult, error) {
    page := 1
    if len(cursor) > 0 && string(cursor) != "null" { // null on the run's first call
        if err := json.Unmarshal(cursor, &page); err != nil {
            return sdk.JobResult{}, err
        }
    }
    feed, err := c.Settings().Get("feedUrl")
    if err != nil {
        return sdk.JobResult{}, err
    }
    ok, retryAt, err := c.Limit("feed").Take()
    if err != nil {
        return sdk.JobResult{}, err
    }
    if !ok {
        return sdk.NotReady(retryAt, "The feed's limit is reached."), nil
    }
    req, err := http.NewRequestWithContext(c, http.MethodGet, fmt.Sprintf("%s?page=%d", feed, page), nil)
    if err != nil {
        return sdk.JobResult{}, err
    }
    res, err := sdk.HTTPClient().Do(req)
    if err != nil {
        return sdk.JobResult{}, err
    }
    defer res.Body.Close()
    if res.StatusCode == http.StatusTooManyRequests {
        return sdk.NotReady(time.Now().Add(time.Hour), "The feed asks us to wait."), nil
    } else if res.StatusCode != http.StatusOK {
        return sdk.JobResult{}, fmt.Errorf("the feed answered %s", res.Status)
    }
    var body struct {
        Rates []rate `json:"rates"` // decimal.Decimal reads a JSON number's text exactly, never through a float
        More  bool   `json:"more"`
    }
    if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
        return sdk.JobResult{}, err
    }
    for _, r := range body.Rates {
        if err := c.Collection("rates").Put(r.Symbol, r); err != nil {
            return sdk.JobResult{}, err
        }
    }
    if body.More {
        return sdk.Continue(page+1, 0), nil
    }
    return sdk.Done(fmt.Sprintf("Read %d pages of rates.", page)), nil
}
```

## Settings and limits

**Settings** are set by a user on the Plugins page, once for the whole installation, the same for every owner, unless
the manifest marks one `perUser`: each user then sets theirs, on the Plugins page too. Declare each under `settings`,
with its `label`; `secret` (it can be replaced, never read back), `required` (the plugin needs setup while it is unset;
a per-user setting never does) and `perUser` (each user sets it for themselves; only a plugin each user enables may
declare one). Read one with `Settings.Get` (`c.Settings().Get("apiKey")`): the value set now, so a changed setting needs
no restart; `""` while it is unset. A per-user setting answers the calling user's value, and `""` in a call that has no
owner, such as a system job's. Settings are not encrypted at rest; a secret is never in an API answer or the log.

**Limits.** Declare each outside service under `providers`, with `perMinute` and `perDay` (a UTC day). Before every
request to it, take a token with `Limit.Take` (`c.Limit("feed").Take()`). It answers ok, or false with `retryAt`: then
answer `NotReady(retryAt, ...)` from a job, or `sdk.Throttled` from a market-data history, and do not move on to the
next item. The core counts in the database, across every call; a refused take
counts nothing. A user can change the numbers on the Plugins page. If the service itself says it is throttling, wait
the same way. Plugins are trusted, so this is a helper, not a wall: take a token before every request.

## Plugin-valued kinds and asset classes

A plugin may own an **instrument kind**, such as a government bond. Declare it under `instrumentKinds` with
`"valuation": "plugin"`; `equity` is the core's own. A kind belongs to the first plugin enabled for it, and stays its
own. The plugin creates its instruments with `Call.CreateInstrument`, and users buy and sell them in the core's forms
or the plugin's flows, always with the amount paid.

`Plugin.InstrumentKind` registers the **valuation handler**. The core calls it once per figure request, with every
position of the kind (`sdk.Position`, each with every lot it has held, `sdk.Lot`) and every date it needs, ascending,
at most 401 (a chart's 400 and today). It answers `Values[position][date]`, in the instrument's currency, exact:

- `req.NewResult()` starts every value null, which means "cannot value"; set each with `ValuationResult.Set`, or give
  why with `ValuationResult.CannotValue`. An unvalued holding is shown as "–" and the figures say they are partial.
- `Lot.QuantityAt(date)` and `Position.QuantityAt(date)` are the units held at the end of a date. A position with no
  units on a date is not counted, whatever its value.
- Zero is a value; a value below zero is refused, and the holding is unvalued.
- **Never call the network** in the handler, and answer within 5 s: value from the lots and from what the plugin
  stored. Fetch in a job.
- Never store a value you can compute.

```go
// valueNotes values every position of the kind fixed-rate on every date asked: the units held, at par, plus the
// interest accrued since the lot opened or the last year end. It reads only what the plugin stored, never the network.
func valueNotes(c *sdk.Call, req sdk.ValuationRequest) (sdk.ValuationResult, error) {
    terms, err := purchases(c)
    if err != nil {
        return sdk.ValuationResult{}, err
    }
    out := req.NewResult() // every value null, "cannot value", until set
    for i, p := range req.Positions {
        if err := c.Err(); err != nil {
            return sdk.ValuationResult{}, err
        }
        for j, date := range req.Dates {
            value := decimal.Zero
            for _, lot := range p.Lots {
                t, ok := terms[lot.Key]
                if !ok && lot.QuantityAt(date).IsPositive() {
                    out.CannotValue(i, "no rate for a note bought outside the plugin")
                    break
                }
                value = value.Add(lot.QuantityAt(date).Mul(decimal.NewFromInt(1).Add(accrued(t.Rate, lot.Opened, date))))
            }
            if out.Errors[i] != "" {
                break
            }
            out.Set(i, j, value.Round(2))
        }
    }
    return out, nil
}
```

```go
// accrued is the share of a unit's par that interest at rate (percent a year) has added from the later of opened and
// the last year end before date, to date.
func accrued(rate decimal.Decimal, opened, date string) decimal.Decimal {
    from, _ := time.Parse(time.DateOnly, max(opened, date[:4]+"-01-01"))
    to, _ := time.Parse(time.DateOnly, date)
    days := decimal.NewFromInt(int64(max(0, to.Sub(from)/(24*time.Hour))))
    return rate.Div(decimal.NewFromInt(100)).Mul(days).Div(decimal.NewFromInt(365))
}
```

**Asset class.** `assetClass` says what the kind's holdings count as in a portfolio's allocation: `stocks`, `bonds`,
`cash` or `other` (when left out). A holding counts wholly in it. Changing it asks for nothing.

## Market-data providers

A market-data provider gives the core's equities their search and their daily prices (an equity is the core's kind,
identified by ticker, exchange MIC and currency). A plugin declares each provider it implements under
`marketDataProviders`, which makes it an installation plugin: a user enables it, orders the providers, and the core
asks them in that order, falling back to the next.

`Plugin.MarketData` registers a provider's handlers (`sdk.MarketData`):

- `MarketData.Search`: the listings a user's text finds, each an `sdk.Candidate` with the provider's own `Code`. An
  error makes the core ask the next provider.
- `MarketData.Code`: the provider's code for an equity, or ok false when it cannot serve it. A user's code wins.
- `MarketData.Prices`: the daily closes of a code from a day on (all it has when from is `""`), each in the instrument's
  currency and main unit (pence divided into pounds), and the splits it knows from that day on, each once: an
  `sdk.PriceHistory` with `Quotes` (`sdk.Quote`: `Date`, `Price`) and `Splits` (`sdk.Split`: `Date`, `New`, `Old`).
  Every price is the close **as traded that day, never adjusted for later splits**. A split's `Date` is the first day
  the instrument trades at the new price; from then each `Old` units are `New` units, so a 10:1 split is `New` 10,
  `Old` 1. A service that adjusts its past prices for later splits has to be converted back: `sdk.AsTraded` multiplies
  each quote by `New`/`Old` of every split after its day. For example, NVIDIA closed at 1,208.88 on 7 June 2024 and
  split 10:1 on 10 June: a service that now says 120.89 for 7 June has adjusted it, and `AsTraded` turns it back. Ask
  the service up to today, so that no later split is missed. Report a spin-off a service lists as a split as it is:
  the core asks the user about odd ratios. When a service gives a split as one number, such as `"10.0000"` or
  `"0.3333"`, `sdk.SplitFactor` turns it into whole `New` and `Old` numbers (1 to 20, smallest `Old` then smallest
  `New`) whose quotient, rounded to 4 decimals, equals the factor rounded to 4 decimals, or the factor and 1 when there
  is none; a factor that is not positive gives 0 and 0. The core's `prices` job calls `Prices` after the markets close,
  one instrument per call. When a limit or the service says to wait, return `sdk.Throttled(retryAt, reason)`: the job
  waits and asks again for the same instrument. Any other error makes the core ask the next provider. When `Prices` is
  set, a successful answer always carries splits, an empty list when there are none; a throttled answer has `RetryAt`
  and `Reason` and no splits key, so nil `Splits` means the provider does not report splits only when `RetryAt` is not
  set. A provider that uses `Prices` sets `minGrodtVersion: "0.23.0"` in its manifest, as an older core does not know
  it.
- `MarketData.History`: the daily closes without splits, for older providers; the core then cannot count a split by
  itself. New providers use `Prices`.

Build each price with `decimal.NewFromString` from the text the service sent, or decode it into `decimal.Decimal`,
never through a float. Take a limit token before every request.

```yaml
# A market-data provider's manifest: grodt-plugin.yaml.
id: demo-quotes
name: Demo quotes
version: "0.1.0"
description: Searches and prices equities with the demo quote service, which needs a key.
# The plugin API this manifest is for.
apiVersion: 2
# MarketData.Prices reports splits; an older core does not know it.
minGrodtVersion: "0.23.0"
marketDataProviders:
  demo: { name: Demo quote service }
providers:
  demo: { perMinute: 30, perDay: 2000 }
settings:
  apiKey: { label: API key, secret: true, required: true }
```

```go
// ExamplePlugin_MarketData is the plugin's main.
func ExamplePlugin_MarketData() {
    sdk.Serve(func(p *sdk.Plugin) {
        p.MarketData("demo", sdk.MarketData{Search: search, Code: code, Prices: prices})
    })
}
```

```go
// prices returns the daily closes of the symbol code from the day from on, or all of them when from is "", as traded,
// and the splits from that day on.
func prices(c *sdk.Call, code, from string) (sdk.PriceHistory, error) {
    var body struct {
        Days []struct {
            Date  string          `json:"date"`
            Close decimal.Decimal `json:"close"`
        } `json:"days"`
        Splits []struct {
            Date  string `json:"date"`
            Ratio string `json:"ratio"` // one number: "10.0000" is 10:1, "0.3333" is 1:3
        } `json:"splits"`
    }
    // Ask up to today, so that a split after the last close is not missed.
    to := time.Now().UTC().Format(time.DateOnly)
    err := ask(c, "history?symbol="+url.QueryEscape(code)+"&from="+from+"&to="+to, &body)
    var wait *throttled
    if errors.As(err, &wait) {
        return sdk.PriceHistory{}, sdk.Throttled(wait.until, "The quote service's limit is reached.")
    } else if err != nil {
        return sdk.PriceHistory{}, err
    }
    history := sdk.PriceHistory{Quotes: make([]sdk.Quote, 0, len(body.Days)), Splits: make([]sdk.Split, 0, len(body.Splits))}
    for _, d := range body.Days {
        history.Quotes = append(history.Quotes, sdk.Quote{Date: d.Date, Price: d.Close})
    }
    for _, s := range body.Splits {
        ratio, err := decimal.NewFromString(s.Ratio)
        if err != nil {
            return sdk.PriceHistory{}, err
        }
        newUnits, oldUnits := sdk.SplitFactor(ratio)
        history.Splits = append(history.Splits, sdk.Split{Date: s.Date, New: newUnits, Old: oldUnits})
    }
    // The service's closes are adjusted for later splits; turn them back into the prices as traded that day.
    history.Quotes = sdk.AsTraded(history.Quotes, history.Splits)
    return history, nil
}
```

```go
// ask takes a token of the provider's limit, then GETs path from the service into out.
func ask(c *sdk.Call, path string, out any) error {
    ok, retryAt, err := c.Limit("demo").Take()
    if err != nil {
        return err
    } else if !ok {
        return &throttled{retryAt}
    }
    key, err := c.Settings().Get("apiKey")
    if err != nil {
        return err
    }
    req, err := http.NewRequestWithContext(c, http.MethodGet, "https://quotes.example.com/"+path, nil)
    if err != nil {
        return err
    }
    req.Header.Set("Authorization", "Bearer "+key)
    res, err := sdk.HTTPClient().Do(req)
    if err != nil {
        return err
    }
    defer res.Body.Close()
    switch res.StatusCode {
    case http.StatusOK:
        return json.NewDecoder(res.Body).Decode(out)
    case http.StatusTooManyRequests:
        return &throttled{time.Now().Add(time.Hour)}
    }
    return fmt.Errorf("the quote service answered %s", res.Status) // never the key
}
```

## Backup destinations

The core makes, encrypts, schedules and prunes backups; a **backup destination** only stores them. The core has one,
the local folder. A plugin adds others, such as a bucket, by declaring them under `backupDestinations`, which makes it
an installation plugin, and registering four handlers with `Plugin.BackupDestination` (`sdk.BackupDestination`); every
one is required:

A destination may declare `locationSettings` under its entry, shaped like `settings` (no `perUser`): then a user may
add several locations of it, each with its own values, and the handlers read the location's values with `Call.Location`
(`c.Location()`), falling back to `c.Settings()` when it is nil, so that one release works with an older core too.

- `BackupDestination.Put(c, name, path)` stores the file at `path` under `name`, replacing a file of that name.
- `BackupDestination.List(c)` returns every file it holds, each an `sdk.BackupFile` (`Name`, `Size`, `Time`).
- `BackupDestination.Get(c, name, path)` writes the file `name` back to `path`.
- `BackupDestination.Delete(c, name)` removes the file `name`.

Rules:

- The file is passed by its path, an absolute path in the core's `TMPDIR`, which the plugin's process shares. No file
  crosses the RPC channel. A name is a plain file name, such as `grodt-backup-20261125T033000Z.db.gz.age`; the SDK
  refuses any other, and a relative path, before a handler runs.
- `Put` and `Get` get 10 minutes, `List` and `Delete` 60 s. Honour the call's context while copying.
- The core reads only Grodt's names from `List` (`grodt-backup-…`) and deletes only those, so a folder or bucket shared
  with other files is safe. List everything; the core filters.
- Its credentials are the plugin's settings, `secret` where they are.
- **The passphrase rule:** a backup holds every user's password hash and every plugin's secrets. So no destination
  but the local folder can be turned on until a user has generated and confirmed a passphrase, and then every backup a plugin's destination
  receives is sealed with age. A plugin destination starts off, keeping 7 once on.
- A destination is `ready`, `needs_setup` (a required setting is unset) or `not_running` (its process does not run on
  the server that asks). The core calls it only while ready.
- `Serve` panics at start, which the Plugins page shows, when the manifest declares a destination the plugin
  registered no handlers for.
- **Test** on the Backups screen puts a 1 KiB file `grodt-backup-test-<16 hex>`, lists it, gets it back, compares and
  deletes it within 30 s, and says which step failed. It works while the destination is off.
- Test your handlers in `go test` against a temporary folder or a fake server. For an S3-compatible service, a local
  S3-compatible server in Docker, started by the test on a free port and removed after it, checks the real client
  library end to end without an account.

```yaml
# A backup destination's manifest: grodt-plugin.yaml.
id: folder
name: Backup folder
version: "0.1.0"
description: Keeps backups in another folder, such as a mounted network share.
# The plugin API this manifest is for.
apiVersion: 2
backupDestinations:
  folder: { name: Another folder }
settings:
  dir: { label: "Folder, an absolute path", required: true }
```

```go
// ExamplePlugin_BackupDestination is the plugin's main.
func ExamplePlugin_BackupDestination() {
    sdk.Serve(func(p *sdk.Plugin) {
        p.BackupDestination("folder", sdk.BackupDestination{Put: put, List: list, Get: get, Delete: remove})
    })
}
```

```go
// folder is the folder the user set, in the setting dir.
func folder(c *sdk.Call) (string, error) {
    dir, err := c.Settings().Get("dir")
    if err == nil && !filepath.IsAbs(dir) {
        err = fmt.Errorf("the folder %q is not an absolute path", dir)
    }
    return dir, err
}
```

```go
// put copies the file at path into the folder as name, through a temporary name, so that a half-written file is
// never one of the backups.
func put(c *sdk.Call, name, path string) error {
    dir, err := folder(c)
    if err != nil {
        return err
    }
    tmp := filepath.Join(dir, "."+name+".part")
    if err := copyFile(c, path, tmp); err != nil {
        os.Remove(tmp)
        return err
    }
    return os.Rename(tmp, filepath.Join(dir, name))
}
```

```go
// list returns every file in the folder; the core keeps only Grodt's names, and never touches the others.
func list(c *sdk.Call) ([]sdk.BackupFile, error) {
    dir, err := folder(c)
    if err != nil {
        return nil, err
    }
    entries, err := os.ReadDir(dir)
    if err != nil {
        return nil, err
    }
    var files []sdk.BackupFile
    for _, e := range entries {
        info, err := e.Info()
        if err != nil || !info.Mode().IsRegular() || strings.HasPrefix(e.Name(), ".") {
            continue
        }
        files = append(files, sdk.BackupFile{Name: e.Name(), Size: info.Size(), Time: info.ModTime()})
    }
    return files, nil
}
```

## Routes

`Plugin.Route` registers a handler the core calls on `POST /api/v1/plugins/<id>/routes/<name>`, with the request's
JSON body, for the logged-in user (for no owner in an installation plugin); its
JSON answer is the response. The core
waits 10 s. Use a route for a client of your own, such as a script; the web app's places use views and actions.

```go
// summary is a route: POST /api/v1/plugins/fixed/routes/summary with {"since": "2026-01-01"} counts the purchases
// made since then.
func summary(c *sdk.Call, body json.RawMessage) (any, error) {
    var in struct {
        Since string `json:"since"`
    }
    if err := json.Unmarshal(body, &in); err != nil {
        return nil, err
    }
    n, err := c.Collection("purchases").Count(sdk.Gte("date", in.Since))
    return map[string]int{"purchases": n}, err
}
```

## Testing a plugin

`sdk/sdktest` calls your handlers in your own test, with a core in memory answering their SDK calls: no core runs, no
database is needed, and nothing is left behind. `sdktest.New` takes the function your `main` gives `sdk.Serve`, and
returns the plugin to call and the core to set up: its `Owner`, its `Today` and `TimeZone`, its `Settings`, what the
ledger calls answer, and what the calls recorded, such as the transactions a batch wrote. You then call a handler as the
core does: `Plugin.View` and `Plugin.Action` (both read as the core reads them), `Plugin.Job` with the run's cursor and
arguments, `Plugin.Route`, `Plugin.Search`, `Plugin.History` and `Plugin.Value`.

A view is read with `ui.ReadView`, so the core's caps are checked, and every target must name a view or an action the
plugin registered: a typo fails the test, where the core would find it only when the user clicked. An action's result
is read with `ui.ReadActionResult`, and one that opens a view must name a registered one.

`sdktest.New` also reads the manifest in the test's folder (your plugin's) and fails the test when it names a handler
your code does not register: a job, a market-data provider, a kind's valuation or panel, a view a navigation entry, an
Add-transaction entry or the Account panel opens, or a backup destination. It is the check `sdk.Serve` refuses to start
the plugin with; a test whose folder has no manifest skips it.

The core is an approximation of Grodt's: it keeps what it is given, and checks none of the ledger's rules, its cash and
its guards. A test that depends on those tests the core, not your plugin; the acceptance tests pin them.

```go
// TestRates is the plugin's own test: sdktest calls the job's handler with a core in memory answering its SDK calls,
// so the test needs no core, no database and no network.
func TestRates(t *testing.T) {
    p, core := sdktest.New(t, func(p *sdk.Plugin) { p.Job("rates", fetchRates) })
    core.Settings = map[string]string{"feedUrl": "https://rates.example.com"}
    core.Taken = false // the provider's limit is reached: the job says so, and asks for nothing
    r, err := p.Job("rates", nil, nil)
    if err != nil {
        t.Fatal(err)
    }
    if r.Result != "notready" || r.Reason != "The feed's limit is reached." {
        t.Errorf("the run is %q, %q; want notready, The feed's limit is reached.", r.Result, r.Reason)
    }
}
```

`sdk.Run` and its `TestCore` are the layer under it: they call any handler with a function of yours answering the core,
for a test that needs none of the core in memory. It returns a `*sdk.Runner`, whose `Runner.Call(ctx, "views/hello", req)`
calls one handler by its full name, such as a view's, and whose `Runner.Handlers` lists the handlers the plugin
registered. Your `main` keeps using `sdk.Serve`.

## Build, install, update and release

**The build tool**, `go tool grodt-plugin build .`, checks `grodt-plugin.yaml` with the core's own reader, then
cross-compiles the main package into `bin/linux-arm64`, `bin/linux-amd64` and `bin/darwin-arm64`, static and without
C (`CGO_ENABLED=0`, `-trimpath`, `-ldflags "-s -w"`). A build that fails on a `go.mod` or `go.sum` that is not tidy
says to run `go mod tidy`. The core starts only the binary for its own platform, and refuses one for another platform,
or one it cannot read and run (`chmod 755`), with a message on the Plugins page.

**Install.** A user installs a release from the app, under Settings → Plugins → **Browse plugins**, which lists every
public repository tagged `grodt-plugin` by the name, description and what it adds from its `grodt-plugin.yaml` (or
`manifest.json`) at the repository's root; tag yours to be listed. A plugin that is not listed installs from its
GitHub address, with a token for a private repository; installing enables it for the user. For a release to be
installable it must hold exactly one `.tar.gz` asset, which unpacks to `<id>/grodt-plugin.yaml` and
`<id>/bin/<goos>-<goarch>`: directories and regular files only, no links, no file twice, under 256 MB, and 512 MB
unpacked. It needs a binary for each platform its users run, and its tag must be `v` plus the manifest's `version`, as
the template's `release.yml` makes it. A release of an older plugin may hold `<id>/manifest.json` instead, which is
read too. A pre-release, `-rc.N` or GitHub's flag, is offered only when the user asks for pre-releases.

**Update.** Grodt checks each installed plugin's repository once a day, and the Plugins page offers "Update to vX.Y.Z
available"; **Check now** checks at once. Updates offer only newer versions: to go back, a user restores the backup
made before the update. An update is installed the same way, with the same preview but no password, and one whose new
version asks for more (see [The manifest](#the-manifest)) waits for confirmation. **Remove:** a user removes it on the
Plugins page, as in the run guide; what it stored stays.

For development, Grodt also reads plugins unpacked by hand in the plugin folder `PLUGINS_DIR` (`make dev` sets it to
`plugins/` in the checkout); replace a folder to update it, delete it to remove it.

**Release.** In the plugin's repository:

1. The SDK's tag must exist in `grodt`, such as `sdk/v1.0.0`.
2. Ignoring any `go.work`: `GOWORK=off go get github.com/grodt-app/grodt/sdk@v1.0.0 && GOWORK=off go mod tidy`.
   Commit `go.mod` and `go.sum`.
3. Set `version` in `grodt-plugin.yaml`, such as `0.2.0`, and commit.
4. `git tag v0.2.0 && git push origin v0.2.0`.

The workflow `release.yml` checks that the tag is `v` plus the manifest's version, runs vet and the tests, builds the
three binaries with the build tool, and attaches `<id>-v0.2.0.tar.gz` (the folder `<id>/` with `grodt-plugin.yaml` and
`bin/`) to the release. It reads the id and the version with `go tool grodt-plugin info id` and
`go tool grodt-plugin info version`.

**Versions.** The SDK is tagged `sdk/v1.x.y`. A minor version only adds; `apiVersion` 1 is every `v1`. A breaking
change would be a new major path (`sdk/v2`) and a new `apiVersion`, which the core checks before it runs anything. A
plugin reports the SDK version it was built with in its health answers, which the Plugins list shows as `sdkVersion`:
none when it has none, as from a `go.work` replace.

From the first SDK tag after the cleanup round, the protocol is frozen: `apiVersion` 1 changes only by addition, and a
plugin built against it keeps working with later cores. A break needs `apiVersion` 2, with both served side by side for
a deprecation window.

## Traps

What plugin authors got wrong before, and what the core does about it:

- **Raw standard output.** go-plugin reads a plugin's standard output, and stops for good at a line longer than
  64 KB; the core then kills the plugin. Never print to standard output (`fmt.Println`). Log to standard error (the
  `log` and `log/slog` defaults); the core shows those lines in its own log at `LOG_LEVEL=debug`.
- **Cancellation in loops.** Go cannot stop a goroutine. When every running call of a plugin has timed out and the
  process keeps using more than half a CPU for about 2 s, the core kills it. Check `c.Err()` in every loop over
  positions, dates, pages or files, and pass the call to every outside request.
- **Panics.** The SDK recovers a panic in a handler and reports it as that call's error, with its stack on standard
  error. A panic in a goroutine the plugin started ends the process, which the core restarts, after 0.5 s, then longer,
  at most 5 s. A plugin that cannot start at all (a missing binary, a bad handshake, a panic in `Serve`) is not tried
  again until it is disabled and enabled; the Plugins page says why.
- **SDK calls after the call.** A goroutine that outlives its call cannot call the core: work within the handler.
- **Required keys.** `id`, `name`, `version`, `description` and `apiVersion` are required, and the folder's name must
  be the id. Every other key may be left out.
- **Manifest errors** are on the Plugins page, not in the server's console. Run `go tool grodt-plugin build .`, which
  reads it as the core does.
- **A manifest names every handler.** `sdk.Serve` refuses to start the plugin, and `sdktest.New` fails the test, when
  the manifest names a handler the code does not register: a job, a market-data provider, a kind's valuation or panel,
  a view a navigation entry, an Add-transaction entry or the Account panel opens, or a backup destination. Register each
  one in the function you give `Serve`.
- **Positive amounts.** A withdrawal, a fee and a sale have positive amounts; the type says the direction.
- **Source.** A plugin lists, updates and deletes only its own rows (source = its id), and none the owner edited.
- **One process for every user.** Each plugin is one process for all the owners' calls, so a package-level variable is
  shared by every one of them: never keep an owner's data, such as a setting or a secret, in one. Keep it in the call,
  or in the owner's collection.
- **Duplicates.** A batch sent again writes no transaction twice: each `sdk.Result` says `Duplicate`. Do not count a
  duplicate as written. A document write has no key, so it writes again, the last one winning.
- **Keys from the flow key**, not from a random value made in the action, or a retry writes twice.
- **Views are inline**, drawn by the core in a labelled frame, not an iframe: there is no HTML, CSS or script.
- **Values are not text.** Give amounts, dates and ratios as values; at most 20 digits before the point and 8 after it; decimals as JSON strings.
- **Caps.** Text over its length is refused whole. Keep to `sdk.MaxText`, `sdk.MaxLabel`, `sdk.MaxParams` and
  `sdk.MaxParam`.
- **Missing values.** An empty or unreadable field is not in the values.
- **No time zone.** `Call.Today` answers `""` until the owner chose one, and the ledger refuses writes; say so in a
  view, answer `NotReady` in a job. `Call.TimeZone` is nil until then, and the owner's zone after: turn an outside
  system's UTC time into the owner's date with it, so that a trade at 23:30 is booked on the right day.
- **Installation plugins have no owner.** Their calls have no ledger and no owner collections.
- **Floats.** Money and quantities are `decimal.Decimal` from end to end. Never `float64`, not even to parse.
- **Decimals of quantities and prices.** The core keeps every decimal of a quantity and a price as sent, so a price or
  a quantity with more than 8 decimals is fine, and units are never cut. An amount is money: round it to its currency's
  minor unit with `sdk.RoundCash`, as the table `sdk.Currencies` says.
- **Network in a valuation.** Never: it has 5 s for every position and date. Fetch in a job.
- **Account figures in a valuation.** Never: `Call.AccountFigures` values the account's holdings, which would call the valuation again; the core refuses it there.
- **Outside requests.** Send every request to an address a user can set, such as a feed URL or an API's base URL,
  with `sdk.HTTPClient()`: it has a timeout, follows a redirect only within the same scheme and host, and refuses an
  address on the server's own networks (loopback, private, link-local, multicast, and the 100.64.0.0/10 and
  169.254.0.0/16 ranges), so that a typed address cannot reach a service inside them. A service on the user's own
  network needs the manifest key `privateNetwork`, which the user confirms when enabling the plugin.
- **Twice.** Every job call, batch and action may run twice. Write by key.

## Every SDK call

| Call | Where | What it does |
|---|---|---|
| `sdk.Serve` | `main` | runs the plugin with the handlers it registers |
| `sdk.HTTPClient` | any call | a client for outside requests: a timeout, same-host redirects only, no private addresses unless the manifest asks for `privateNetwork` |
| `Plugin.View` | register | a view |
| `Plugin.Action` | register | an action |
| `Plugin.Route` | register | a route |
| `Plugin.Job` | register | a job's handler |
| `Plugin.InstrumentKind` | register | a kind's valuation handler |
| `Plugin.MarketData` | register | a market-data provider: `MarketData.Search`, `MarketData.Code`, `MarketData.Prices`, `MarketData.History` |
| `Plugin.BackupDestination` | register | a backup destination: `BackupDestination.Put`, `BackupDestination.List`, `BackupDestination.Get`, `BackupDestination.Delete` |
| `Call.Owner` | any call | the owner's id, `""` for none |
| `Call.Settings`, `Settings.Get` | any call | a setting's value |
| `Call.Limit`, `Limit.Take` | any call | a token of a provider's limit |
| `Call.Jobs`, `Jobs.Enqueue` | any call | queue a run of one of the plugin's jobs |
| `Call.Collection` | any call | a collection: `Documents.Put`, `Documents.Get`, `Documents.Delete`, `Documents.Query`, `Documents.Count` |
| `Call.Today` | an owner's call | the owner's today |
| `Call.TimeZone` | an owner's call | the owner's time zone, nil while they have none |
| `Call.OwnTransactions` | an owner's call | the plugin's own rows |
| `Call.Positions` | an owner's call | positions of the plugin's kinds on a date |
| `Call.HeldInstruments` | an owner's call | instruments of the plugin's kinds ever held |
| `Call.AccountFigures` | an owner's call | an account's figures on dates |
| `Call.PaidInAndWithdrawn` | an owner's call | an account's rows paid in and withdrawn |
| `Call.Commit` | an owner's call; a system job's for shared documents only | a batch: `Batch.CreateTransaction`, `Batch.UpdateTransaction`, `Batch.DeleteTransaction`, `Batch.PutDocument`, `Batch.DeleteDocument` |
| `Call.Converge` | an owner's call | make the plugin's rows under a prefix match the expected ones |
| `Call.CreateInstrument` | any call | create or find an instrument of the plugin's kind |
| `sdk.AsTraded` | any call | turn prices adjusted for later splits back into the closes as traded |
| `sdk.SplitFactor` | any call | turn a split's single factor into its whole `New` and `Old` numbers |
| `sdk.Run`, `sdk.TestCore`, `sdk.Runner`, `Runner.Call` | a test | call a handler in this process, with a function of yours answering the core |
| `sdktest.New` | a test | a plugin with a core in memory: `sdktest.Plugin.View`, `sdktest.Plugin.Action`, `sdktest.Plugin.Job`, `sdktest.Plugin.Route`, `sdktest.Plugin.Search`, `sdktest.Plugin.History`, `sdktest.Plugin.Value` |

`sdk/ui` (`ui.ReadView`, `ui.ReadActionResult`) and `sdk/manifest` (`manifest.Read`) are the core's own readers, for a
plugin's tests.

## Not built yet

These are in Grodt's plans but not in the SDK; do not look for them: before-hooks on ledger writes, after-commit
events, custom screens in a sandboxed frame, a kind valued by quotes the plugin writes (`valuation` is only
`"plugin"`), the account menu item, the account badge, the holding menu item, the feed item, and the components and
fields the design names beyond those open to plugins (table, chart, steps, progress; textarea, number, range,
checkboxes).
