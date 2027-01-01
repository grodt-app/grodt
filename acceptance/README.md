# Acceptance tests

Black-box tests: each test starts the built `grodt` binary on a fresh, empty data folder and talks to it only over HTTP.

## What belongs here

An acceptance test is for what only the running binary shows: `grodt serve`'s wiring, the other commands, the plugin host and the SDK over gRPC, backups and restore on disk, plugin installs and updates, the image, the browser, and every route's access rules. Every other behaviour is tested at the lowest level that shows it: a rule's unit test beside it, a query's test on SQLite, an in-process API test only for what no lower test shows, as below.

Run them all with:

```sh
make acceptance
```

It builds `bin/grodt`, installs Playwright's Chromium if it is missing, and runs `go test -count=1 ./acceptance/...`. Each test starts the binary on a fresh data folder of its own (`dbtest.New(t)`, given as `DATA_DIR`): the server is killed and the folder goes when the test ends, and a failing test prints the log of every server it started.

To run one test by hand, after `make build`:

```sh
GRODT_BIN="$PWD/bin/grodt" go test -count=1 -run TestHealthAndMeta ./acceptance/
```

A test that measures time does not run by default: `TestATenYearChartAnswersInUnder100ms` asserts that a ten-year chart answers within 100 ms, so it runs only when `GRODT_PERF` is set.

```sh
GRODT_PERF=1 GRODT_BIN="$PWD/bin/grodt" go test -count=1 -run TestATenYearChartAnswersInUnder100ms ./acceptance/
```

## Against the image

`make acceptance-image` builds the image (`make image`) and runs the same tests against it: with `GRODT_IMAGE` set, `TestMain` makes `GRODT_BIN` a script that runs `docker run` on the image where the binary would run, so every helper and browser spec works unchanged. The container runs as the install script runs it (as the image's user 65532, read-only, `/tmp` a tmpfs, its data folder `/data`), with the plugin folder a test makes mounted at the same path. That folder is the tests', as a plugin folder is a user's, so Grodt and its plugins read it as anyone's and cannot write it. The data folder, the plugin cache and the backup folder are mounted read-write, and the tests make them writable for everyone. Two differences only tests need:

- host networking, so that the tests reach the server on `127.0.0.1`;
- the host's process namespace, so that the pids its plugins report are the tests' to check. The tests cannot signal them, as they belong to another user, so a plugin that must stop is asked to stop itself (the probe's route `stop`).

It gets only `DATA_DIR`, `HOST`, `PORT`, `ORIGINS`, `TRUSTED_PROXIES`, `LOG_LEVEL`, `PLUGINS_DIR`, `PLUGIN_CACHE_DIR`, `BACKUP_DIR`, `GRODT_TEST_SECRET`, `GRODT_TEST_JOBS` (whose folder is mounted too), `GRODT_TEST_FX_URL`, `GRODT_TEST_NOW`, `GRODT_TEST_GITHUB_URL` and `GRODT_TEST_MIGRATE_UP_TO` from the tests' environment, and not their `TMPDIR`. The data folder (`DATA_DIR`) is mounted read-write at its own path, and `startServer` and the commands make it writable for everyone, so that the image's user writes the database there; its files belong to that user, so the tests that open the database itself are skipped there (`openData`). The backup folder (`BACKUP_DIR`) is mounted read-write at its own path, or, while it is missing, the folder that holds it, so that a test can create it later; the tests make it writable for everyone (`backupFolder`), so that the image's user writes its backups there, as files of user 65532 with mode 0600 that only the image reads back. The plugin cache (`PLUGIN_CACHE_DIR`) is mounted read-write at its own path, and the tests make it writable for everyone (`backupFolder`), so that the image's user writes plugins there. The folder the probe's backup destination stores in, `PROBE_BACKUP_DIR` (a variable of the tests only, which the image does not get), is mounted read-write at its own path, and the tests make it writable for everyone. The folder of each file named as an argument, such as the backup `grodt restore` reads, is mounted read-only at its own path. `srv.kill()` kills the container and `srv.stop()` stops it. A test that cannot hold against the image calls `inImage(t, why)` to skip there; only `TestWithoutPluginsDirNoFolderBesideTheBinaryIsRead` does. Each container is named `grodt-acceptance-<run>-<n>`, the pid of the run that started it and its count of servers, and carries the label `grodt-acceptance`, whose value is that pid; `TestMain` removes, before the tests, those of a run that has ended, such as one killed before its cleanup.

It runs only on Linux, and `TestMain` refuses to start elsewhere: on macOS the pids the plugins report are those of Docker's Linux VM, and a cleanup would signal whichever Mac process has the same number. On a Mac, run it in the dev container (`make shell`), which shares the VM's process namespace. There the folders mounted into the image are under `/var/tmp`, the container's `TMPDIR`, which is the VM's own folder at the same path.

## A new acceptance test

Add a `_test.go` file in this folder, in package `acceptance`. Import nothing of the core but the API's request and response types and `internal/dbtest`: a test that must read or change the database asks the helpers of `internaldb_test.go`, the one file that opens it.

```go
func TestSomething(t *testing.T) {
	t.Parallel()
	_, c := start(t, zone("Europe/Budapest")) // a server on a new data folder, set up with Adam, logged in as them

	var meta struct{ ServerVersion string }
	if status := c.Do("GET", "/api/v1/meta", nil, &meta); status != http.StatusOK {
		t.Fatalf("GET /api/v1/meta = %d", status)
	}
}
```

The harness and the fixtures are in four files, which are the reference:

- `harness_test.go`: the process and the wire. `startServer(t, dataDir)` runs `grodt serve` with `PORT=0`, reads its port from its line "listening" and waits until it is healthy, printing what it logged when it does not; `srv.URL`, `srv.output()`, `srv.setupCode()`, `srv.kill()` (SIGKILL) and `srv.stop()` (SIGTERM, as a service manager would); `runGrodt` and `runGrodtWithInput` run a subcommand; `apitest.NewClient` and `c.Do(method, path, body, out)` talk HTTP, keeping cookies and sending a matching Origin header. `startServer` and `runGrodt` pass the test's environment to the binary, so `setEnv` sets a variable for it. `startServer` gives each server a backup folder of its own unless the test set one (`withBackupDir`): a fresh install backs up at its first start, unless the first user's time zone reaches the schedule first (see "Waiting on jobs").
- `fixtures_test.go`: `start(t, opts...)` starts a server and sets it up with Adam, logged in as them, and applies opts; `zone`, `user` (a second user, from `createUser` and `newClientAs`).
- `helpers_test.go`: `apitest.Eventually` and `apitest.Never` (wait for a state, or prove it does not come, saying what the last check saw); `apitest.Call[T]` and `route[T]`; `probeJob[T]`, which runs one of the probe's jobs; `wantPluginError`, which checks the status, the code and Grodt's own message naming a plugin.
- `internaldb_test.go`: the only file that opens the database, for what a test cannot see over HTTP: the tables a backup holds, a session's times, the age of batch keys, a delete's trigger.

`testdata/probe` is the test double every plugin test installs, built once per run with the build tool from a copy whose `replace` points at this checkout's `sdk/` (`installProbe` puts it in a plugin folder). What it serves, and the file in its folder that switches each part, are in its package comment (`testdata/probe/main.go`), the reference. A provider with the file `splits-<provider>` in the probe's folder when the plugin starts reports through `Prices` instead of `History`: the same quotes divided by each split's ratio from the split's day on, and the splits in the file on or after the day asked for, one per line `<date> <new>:<old>`, read on each call. `testdata/plugins/` holds the manifest cases: `example` is valid, `unknown-key`, `wrong-api` and `misnamed` have one error each, and `no-manifest`, `.hidden` and `notes.txt` are not plugins.

No test asks an outside service: `TestMain` points the fx job at a closed port, and `withFakeRates`, `fakeGitHub` and `withTestJobs` give a test a fake of its own.

A test starts with `t.Parallel()` unless it measures time (its comment says "measures time"), and uses `setEnv`, never `os.Setenv`.

Assert the behaviour, not the internals:

- the answer: the status, the field, the code and Grodt's own message, or the screen described as the user sees it;
- never a log line, a library's own error text, a count of the core's jobs or a whole JSON struct with every optional key: each changes for a reason the test is not about;
- no SQL outside `internaldb_test.go`.

Where a screen or a list is the answer, describe it in lines and compare the description (`wantHome`, `describeHolding`), rather than checking one field at a time.

### Waiting on jobs

A wait passes on the slower CI runners too, so it waits for the state it needs, never for an action to land inside its timeout. The release of v0.4.0 failed three times on waits that passed locally:

- Wait on the run you started, by its id (`apitest.WaitForRun`). A job's `Last` is its newest finished run and `Active` its one unfinished run: two different rows.
- "Run now" while a run is active starts none: it answers the active run and makes it due. Wait for a run to finish before you press it again, as `backups.spec.ts` does.
- A failed call leaves its run queued for a retry a minute or more ahead, until the fifth failure. A test that reuses the job finishes that run first, as `refusedCall` does.
- A fresh install catches up its missed 03:30 backup at start, but setting the first user's time zone moves the schedule's start to then, and whichever lands first wins. Don't require a start backup after a zone change; wait until none is running or about to run, as `fillEveryKind` does.
- Write a file the probe reads by a rename (`scriptJob`), so a call never reads it half written.

## An in-process API test

A behaviour that is not the running binary's own, and that no lower test shows (a rule's unit test, a query's test on SQLite, a handler's test in `internal/server`), is tested in-process, beside the package that owns it: `apitest.Start(t)` starts the real handler on a fresh migrated SQLite database, behind `httptest`, and returns a client logged in as Adam; `configure` changes `server.Config` before it starts, `s.User(t, name)` makes another user, and `s.StartJobs(t)` runs the core's jobs. Assert with `apitest.Must[T]`, `Want`, `Equal` and `WantInvalid`; `internal/places/targets_api_test.go` is the example. Add a `<area>_api_test.go` file in package `<pkg>_test`, start with `t.Parallel()`, and expect it in `make test`.

## A new resource with an id: register it for the isolation test

`TestNoUserReachesAnotherUsersResourceByItsId` (`isolation_test.go`) reads `grodt routes`, logs in as a second user and sends every route whose path takes a parameter, with each method it accepts, to the first user's resource. Each must answer 404 `not_found`; a `GET` must still answer 200 to the owner afterwards. Writes are sent with the body `{}`, so a handler must find the resource by id and owner before it validates the body. A route with a parameter that no registration names fails the test. A route whose parameter names something all users share, such as a plugin id, is listed in `sharedRoutes` instead, with the test that covers it.

So a ticket that adds such a route adds one entry to `ownedResources` in `isolation_test.go`: a function that creates the resource as the user logged in on `c` and returns the addresses that name it, keyed by the route path as `grodt routes` prints it, without the method:

```go
"brokerage": func(t *testing.T, c *client) map[string]string {
	var b struct{ ID string }
	if status := c.Do("POST", "/api/v1/brokerages", map[string]any{"name": "Broker"}, &b); status != http.StatusCreated {
		t.Fatalf("creating a brokerage = %d", status)
	}
	return map[string]string{"/api/v1/brokerages/{id}": "/api/v1/brokerages/" + b.ID}
},
```

## A new browser test

Use a browser only for what needs one. Add a `*.spec.ts` file to `web/browser/`. Each spec file gets its own server on its own empty data folder (see `browser_test.go`); its address is Playwright's `baseURL`, so pages are opened by path, its setup code is in `process.env.SETUP_CODE`, its data folder in `process.env.DATA_DIR`, so that a spec can run a subcommand of `process.env.GRODT_BIN`, such as `create-instrument` (see `trades.spec.ts`), its plugin folder, empty at the start, in `process.env.PLUGINS_DIR`, and the test plugin's binary in `process.env.PROBE_BIN` (see `plugins.spec.ts`). To start logged in, call `logIn(page.request)` from `web/browser/session.ts` first: it creates the first user if there is none and logs the page in. `enableMarket(page)` from `web/browser/market.ts` installs and enables the test plugin as the market-data providers `market` (see `prices.spec.ts`), in the folder `marketDir()`. A second helper of the same name, `enableMarket(page.request)` in `web/browser/session.ts`, installs and enables the probe as the market-data providers of `testdata/market`, for a spec that searches for equities (`trades.spec.ts`, `equities.spec.ts`); shortcut: two helpers, merge them when a spec needs both.

```ts
import { expect, test } from "@playwright/test";
import { logIn } from "./session";

test("the home page renders", async ({ page }) => {
  await logIn(page.request);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Grodt" })).toBeVisible();
});
```

Tests in one spec file share that file's server and data folder. Playwright runs Chromium only, headless.

With `SCREENSHOTS_DIR` set in the environment of `make acceptance` (a folder outside the checkout, such as `/var/tmp/adb-86` in the dev container), a spec that takes screenshots for a review saves them there (`panels.spec.ts`); without it, none are taken.
