# Grodt

A self-hosted portfolio tracker: a Go core with an embedded React web app, on an embedded SQLite database.

Running a Grodt (install, plugins, backups and restore, updates, a proxy, every setting and command) is the run guide, `docs/running.md`, linked from `README.md`.

## Setup

- On macOS and Windows (through WSL2), the checks run in the dev container: install Docker (Docker Desktop or OrbStack on a Mac; `git` and `make` come with Apple's command line tools), then run `make shell` from the repository root. It opens a Linux shell in this checkout with the pinned Go, Node, the Docker CLI with Compose, and Playwright's Chromium with its system libraries. Run the other `make` targets in it, not on the host.
- On Linux, use the dev container the same way, or install Go (version in `go.mod`), Node (version in `.nvmrc`) and Docker, as CI does.
- The `make` targets fetch everything else: npm packages, staticcheck, gitleaks and Playwright's Chromium. Natively, Chromium may need system libraries; CI installs them, see `.github/workflows/ci.yml`.
- Run `make hooks` once per clone. The hook runs gitleaks through Go, so on a host without Go, commit in the dev container.

## Commands

Run these from the repository root. Every Go target builds `web/dist` first, because the binary embeds it.

- `make build`: builds `bin/grodt`.
- `make dev`: serves on http://127.0.0.1:58080, with its data in `/var/tmp/grodt-dev` and the plugins of this checkout; stop it with Ctrl-C.
- `make catalogue`: serves PiggyBank's catalogue on http://127.0.0.1:58081, every component's examples in light and dark; dev only, never in the binary; stop it with Ctrl-C.
- `make lint`: before every push; gofmt, `go vet`, `sqlc diff`, staticcheck, the `go.mod` tidy check, then `tsc` and Biome on `web/`.
- `make test`: before every push; needs no database server, as each test gets its own temporary data folder.
- `make acceptance`: the black-box tests; see the rule below for when, and `acceptance/README.md` to write or run one.
- `make image`: the container image `localhost/grodt-app/grodt:dev` for this machine's platform, which `install.sh` runs; `docs/running.md` has every step.
- `make acceptance-image`: the acceptance tests against the image instead of `bin/grodt`; only on Linux, such as in the dev container, because elsewhere the tests refuse to start (`acceptance/README.md`).
- `make screenshots`: retakes the README's screenshots in `docs/screenshots` from the built web app with the sample API answers in `web/screenshots/data`, on a fixed day and without a server; commit them after a change the README's screens show. `make test` fails when the sample answers no longer fit the API, and the run fails on an API call they don't answer.
- `.github/workflows/release.yml`: a pushed tag `vX.Y.Z` (or `vX.Y.Z-rc.N`) tests the amd64 image, pushes `ghcr.io/grodt-app/grodt` for amd64 and arm64 and creates the GitHub release; run on demand, it pushes only `sha-<short commit>`. Only the maintainer pushes tags.
- `make types`: writes `web/src/api.gen.ts` from the Go types in `internal/api`; `make test` fails when it is out of date.
- `make tokens`: writes PiggyBank's tokens (`web/piggybank/src/tokens/tokens.css` and `tokens.ts`) from `DESIGN.md`'s frontmatter; `make test` fails when they are out of date.
- `make components`: writes `sdk/ui/components.json`, the schema of PiggyBank's components open to plugins, from each `<Name>.plugin.ts`, and `sdk/components.gen.go`, the typed builders, and `sdk/GUIDE.md`'s component table; `make test` fails when any is out of date.
- `make sqlc`: writes the `internal/<pkg>/q` packages from each `queries.sql` and the migrations; `make lint` fails when they are out of date.
- `go tool grodt-plugin build|info|schema|new`: the plugin build tool: build a plugin for its three platforms, print its `id` or `version`, print the manifest's JSON Schema, or write a new plugin from the template. See `sdk/GUIDE.md`.
- `make secrets`: gitleaks over the whole git history, configured by `.gitleaks.toml`.
- `make hooks`: installs the gitleaks pre-commit hook; refuses to overwrite a different hook.
- `make shell`: builds the dev container's image (`make dev-image`) and opens a Linux shell in it, in this checkout; `make shell CMD='make lint'` runs one command instead.
- `make dev-image`: builds the dev container's image `grodt-app/grodt-dev` for this machine's user; it fails when its Go or Node is not that of `go.mod` or `.nvmrc`.

## Layout

- Changing what a package does, a table or a migration → `docs/layout.md`.
- Writing a handler, a query or a job → `docs/layout.md`, "How to".
- A plugin or the SDK → `sdk/GUIDE.md`.
- An acceptance test or an in-process API test → `acceptance/README.md`.
- A setting or a command → `docs/running.md`.
- Running Grodt → `docs/running.md`.
- A screen, a component or a token → PiggyBank: `web/piggybank/README.md` is the component index. A screen in `web/src` uses only PiggyBank components: no HTML element, `className`, `style` or CSS; what PiggyBank lacks is added to PiggyBank.
- How a screen looks (colours, type, components and the rules behind them) → `DESIGN.md`.

## Rules

- Take names from `GLOSSARY.md`.
- Every new behaviour gets a test at the lowest level that shows it: a rule is a function in its domain package with a unit test (a table where cases repeat); a query or transaction a test on SQLite (`dbtest`); a handler only decodes, calls and maps errors (`internal/server` tests); an acceptance test for what only the binary shows. Inject the clock, HTTP and plugin calls; don't call `time.Now` or `http.DefaultClient` in a domain package.
- Money and quantities are exact decimals end to end, never floats.
- A new `make` target or command is added to this file in the same change.
- Run `make lint` and `make test` locally before every push (on macOS and Windows, in the dev container); they are the gate. Run `make acceptance` and `make acceptance-image` too when the maintainer asks, or for a change to a migration, an API route or its answer, a screen or form, the plugin host or SDK, backups and restore, or the image, and before a release tag. CI runs the same targets on a pull request to `main` and on demand ("Run workflow"), and builds amd64, which a Raspberry Pi cannot test. Fix a red run before anything else.

## Issues and names

- Issues and pull requests are on GitHub, `grodt-app/grodt`; `CONTRIBUTING.md` says how to contribute.
- One `GLOSSARY.md` at the repository root holds the domain's names: use its terms, not the synonyms it avoids.
