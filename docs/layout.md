# Layout: what each part of the repository holds

The detail behind `AGENTS.md`'s Layout. Read it before changing what a package is responsible for, adding a table or a migration, or writing a route, a query or a job: it says which package is the only writer of which table, and how to use the core's helpers.

| Package | Its job | Tables it alone writes | Entry points |
| --- | --- | --- | --- |
| `db` | Opens the SQLite file and migrates it. | — | `db.Open`, `db.BeginFunc`, `db.LockDir` |
| `api` | The API's request and response types, the strict request decoder and the TypeScript generator. | — | `api.Decode`, `api.TypeScript`, the request and response types |
| `designtokens` | PiggyBank's design tokens, generated from DESIGN.md's frontmatter. | — | `designtokens.Generate`, `make tokens` |
| `auth` | The server's users: sessions, passwords and the setup code. | `users`, `sessions`, `setup_code` | `auth.CreateUser`, `auth.CreateSession`, `auth.Hasher` |
| `limits` | The rate limits of the server's routes and of a plugin's provider calls: the count of each key in its window. | `limit_counters` | `limits.Take`, `limits.GiveBackLimit`, `limits.RetryAfter` |
| `format` | Figures as the text a screen shows, in a user's locale. | — | `format.For`, `format.FromAcceptLanguage` |
| `storage` | Plugin storage: JSON documents in the collections a manifest declares. | `plugin_collections`, `plugin_documents` | `storage.Scope`, `storage.Put`, `Get`, `Query`, `Delete` |
| `ledger` | Transactions, instruments and cash, and each owner's own name and share of an instrument. | `transactions`, `instruments`, `instrument_overrides`, `instrument_additions`, `instrument_hidden`, `instrument_kinds`, `owner_deleted_rows`; deletes `accounts` and `portfolios` with their transactions | `ledger.Ledger`, `ledger.Writer`, `ledger.Own` |
| `splits` | Stock splits: the splits of an instrument, how each stands for an owner, and the price scale it gives. | `instrument_splits`, `kept_splits` | `splits.Decide`, `splits.Report` |
| `places` | Where a user's money is held and what it is for: brokerages, accounts, portfolios and plan lines. | `brokerages`, `accounts`, `portfolios`, `plan_lines` | `places.CreateAccount`, `places.CreatePortfolio`, `places.CreatePlanLine`, `places.Accounts` |
| `imports` | Reads a broker's CSV file, plans the ledger rows it means and keeps the saved mapping of each account. | `import_mappings` | `imports.Read`, `imports.Plan`, `imports.Store` |
| `jobs` | The job scheduler: jobs and runs as rows, claimed and called in short pieces. | `jobs`, `job_runs` | `jobs.Scheduler`, `jobs.Handler`, `jobs.Done`, `Continue`, `NotReady` |
| `plugins` | Finds the plugins and their manifests, hosts them and makes their calls; holds their enablements, settings and provider limits. | `plugin_enablements`, `plugin_settings`, `plugin_provider_limits`, `plugin_user_settings` | `plugins.NewScanner`, `plugins.NewHost`, `plugins.Snapshot`, `plugins.Enable`, `plugins.Settings` |
| `dbtest` | A test's own empty data folder and migrated database. | — | `dbtest.New`, `dbtest.Open`, `dbtest.NewAt` |
| `fx` | The core's exchange rates: the fx job, and the rate of a pair on a date. | `fx_rates`, `fx_currencies` | `fx.Job`, `fx.Rates`, `fx.Rate` |
| `installs` | Installs a plugin from a GitHub release: the client, the archive check and unpack, and the Manager of `plugin_installs` and the plugin cache. | `plugin_installs` | `installs.NewManager`, `installs.Place`, `installs.ParseRepo`, `installs.Newer` |
| `updater` | Grodt's self-update: the updater container's release check, its socket protocol and the client Grodt uses; the Docker Engine calls. | — | `updater.Updater`, `updater.Client`, `updater.Registry`, `updater.Engine` |
| `backup` | The core's backup and restore, the locations and the backup job. | `backup_results`, `backup_settings`, `backup_locations`, `backup_location_settings` | `backup.Make`, `backup.Restore`, `backup.Job`, `backup.Transient` |
| `batch` | A plugin's atomic batch of ledger and document writes. | `plugin_batch_operations` | `batch.Run`, `batch.Transaction` |
| `prices` | The quotes store, the prices job, the provider codes and the market-data provider order. | `quotes`, `instrument_prices`, `provider_codes`, `market_data_provider_order` | `prices.Job`, `prices.Quotes`, `prices.SetCode`, `prices.ProviderOrder` |
| `demo` | A made-up household's data for grodt demo. | — | `Seed` |
| `figures` | Computes the figures of every screen on each request; stores nothing. | — | `figures.Book`, `figures.Dates`, `figures.Memo` |
| `screens` | Builds the answers of the screen endpoints from the values a handler loaded: the formatter, the names, the figures. Reads nothing, calls nothing. | — | `screens.Home`, `screens.Account`, `screens.CheckChart` |
| `server` | The core's HTTP API and the web app's file server. | — | `server.New`, `server.Server`, `server.Access` |
| `cmd/grodt` | The binary and its commands. | — | `cmd/grodt/main.go`; `cmd/gentypes`, the generator `make types` runs |
| `web` | The React app and its browser tests; `embed.go` embeds the build. | — | `web/src`, `browser/` |
| `sdk` | The plugin SDK, its own Go module, which the core uses through a `replace` in `go.mod`; `sdk/GUIDE.md` documents every call. | — | `sdk.Serve`, the `Call` handle |
| `acceptance` | Black-box tests of `bin/grodt` over HTTP, with the test plugin `testdata/probe`. | — | `acceptance/README.md` |

## How to

- A route: `s.handle(pattern, access, h)` with `Anyone` or `User`; `grodt routes` lists them; a route with an id adds its resource to `ownedResources` in `acceptance/isolation_test.go`.
- A request body: `decodeBody` into a type of `internal/api` (strict, 1 MiB), or `decodeOptionalBody` when the body may be empty.
- An error answer: return an `*apiError` built with `newError`, `invalid`, `invalidField`, `conflict` or `errNotFound`; `handle` writes it with `writeErr`.
- An owned resource: `owned[T]` reads one row for the path's `{id}` and the logged-in user; another user's is `errNotFound`, never a 403.
- The caller and their format: `currentUser(r)`; text in their format with `format.For(...)`.
- SQL: a named query in the package's `queries.sql`, `make sqlc`, then `q.New().X(ctx, d, …)`. Hand-written SQL uses `Exec`, `Query`, `QueryRow` and `Begin` on `db.Querier`, which rewrites the `$n` placeholders and converts values; sqlc's generated code uses the `*Context` methods; both run through the same write guard.
- A transaction: `db.BeginFunc`; there is one writer, so keep it short.
- A refused write: `db.IsUniqueViolation`, `db.IsForeignKeyViolation`.
- A transaction write: `ledger.Writer`, never SQL on `transactions`.
- Money and quantities: `decimal.Decimal`, `db.Decimal` across SQL, `db.Time` for times.
- A core job: an entry in `coreJobs` (`internal/server/jobs.go`) that answers `jobs.Done`, `Continue` or `NotReady`.
- A table of transient state: add it to `backup.Transient`.
- A test: a rule's unit test beside it, a query's test on SQLite with `dbtest` (it starts from `dbtest.Seed` and names its rows by `dbtest`'s ids), a screen's value test in `internal/screens`, a handler's in `internal/server`, an acceptance test for what only the binary shows.

## Errors

A handler returns an error, and `handle` writes it. A domain package returns a sentinel or a typed error (`ledger.ErrKeyTaken`, `installs.Error`, `fx.Missing`, `backup.TestError`) that the handler maps to an `*apiError`; anything else is a 500, which is logged and tells the client nothing.

## Layers

A package may import ours only from a lower layer, never one of its own:

| Layer | Packages | May import |
| --- | --- | --- |
| 0 | `db`, `api`, `updater` | none of ours |
| 1 | `splits` | layer 0 |
| 2 | `auth`, `format`, `storage`, `ledger`, `places`, `imports`, `jobs`, `limits`, `plugins`, `dbtest` | layers 0–1 |
| 3 | `fx`, `installs`, `backup`, `batch`, `prices` | layers 0–2 |
| 4 | `figures`, `demo` | layers 0–3 |
| 5 | `screens` | layers 0–4 |
| 6 | `server` | layers 0–5 |
| 7 | `apitest` | layers 0–6 |

- A `q` package imports `internal/db` only, and only its parent package and that parent's tests import it.
- `cmd/...` may import any of them; nothing under `internal/` imports `cmd/...`.
- No file under `sdk/` imports `github.com/grodt-app/grodt/internal/...`.
- Imports of `sdk/...` by the core are free: the SDK sits below every layer.
- Test files count, except that a `_test.go` file may import `internal/dbtest` and `internal/apitest` from any layer.

`internal/layers_test.go` enforces this: a new package gets a layer there and here, in the same change.
