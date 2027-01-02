# Running Grodt

This guide takes you from nothing to a running Grodt with plugins and backups, and keeps it running: updates, HTTPS,
every setting and command, and what to do when something is wrong. Writing a plugin is another guide,
[`sdk/GUIDE.md`](../sdk/GUIDE.md).

Grodt is published as an image, `ghcr.io/grodt-app/grodt`, for `linux/arm64` and `linux/amd64`. The commands below are
for a Linux server with Docker, such as a Raspberry Pi or a small PC.

## Contents

- [Install](#install)
- [First start](#first-start)
- [Plugins](#plugins)
- [Stock splits](#stock-splits)
- [Backups](#backups)
- [Updates](#updates)
- [HTTPS through a proxy](#https-through-a-proxy)
- [What Grodt contacts](#what-grodt-contacts)
- [Every setting](#every-setting)
- [Every command](#every-command)
- [Logs, health and troubleshooting](#logs-health-and-troubleshooting)

## Install

**What you need:**

- a 64-bit Linux machine, `linux/arm64` (a Raspberry Pi 4 or 5 with a 64-bit OS) or `linux/amd64`;
- Docker 23 or later (the install line's `-q` needs it; Debian's own `docker.io` package is older: install Docker from docker.com).

**1. Install:**

```sh
docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh
```

`--pull always` fetches the newest image on every run, so the same line installs and updates; `-q` keeps Docker's
download output off the screen.

It does five things:

- pulls the image, or uses the copy on this machine when it cannot pull;
- stops and removes a container named `grodt`, when there is one; its volume stays;
- starts Grodt in a container named `grodt`, with `--restart unless-stopped`, a read-only filesystem, `/tmp` in memory,
  and its data in the Docker volume `grodt`, mounted at `/data`;
- waits until Grodt is healthy, up to a minute;
- prints the address, with a setup code ([First start](#first-start)): `http://127.0.0.1:47638` on this machine and
  `http://<this machine's network address>:47638` from another one, such as a laptop opening a headless server.

It prints only these steps and the result. When a step fails, it says which, with Docker's own message, and stops. To
see all of Docker's output, run it with `--verbose`:

```sh
docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh -s -- --verbose
```

The volume `grodt` holds everything: the database `grodt.db` with its `-wal` and `-shm` files, `grodt.lock`, the plugin
cache in `plugins/` and the local backups in `backups/`. It outlives the container, so an update keeps the data;
removing the volume deletes it.

The script writes no file. When `~/.grodt/grodt.env` exists, it passes that file to the container, for settings such as
`ORIGINS` ([HTTPS through a proxy](#https-through-a-proxy)); `GRODT_DIR` moves the folder. Create the file yourself, and
run the install line again after changing it.

Grodt is published on port `47638`, on every interface. To set the port of a first install, give the script the variable
before `sh`, such as `8090`, or `127.0.0.1:47638` for this machine only, which then prints only that address:

```sh
docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | GRODT_PORT=8090 sh
```

A run without `GRODT_PORT` keeps the port the existing container publishes, so an install on `8080` stays there
until it is run with `GRODT_PORT=47638`. To install or update to a version, name it
in the image: `docker run --rm -q --pull always ghcr.io/grodt-app/grodt:<version> install | sh`.

`GRODT_NAME` names the container and the volume, so that a test can run beside a real install:

```sh
docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | GRODT_NAME=grodt-test GRODT_PORT=8090 sh
```

### By hand, without the script

Run the same line the script runs:

```sh
docker run -d --name grodt --restart unless-stopped --read-only --tmpfs /tmp \
  -p 47638:8080 -v grodt:/data ghcr.io/grodt-app/grodt
```

- `--name grodt` names the container, and `-v grodt:/data` puts its data in the Docker volume `grodt`, at the data
  folder, `/data`;
- `--restart unless-stopped` starts it again after a reboot;
- `--read-only` makes the container's own filesystem read-only, and `--tmpfs /tmp` gives it a folder in memory for a
  plugin's temporary files;
- `-p 47638:8080` publishes Grodt's port, `8080` in the container, on the host's port `47638`;
  `-p 127.0.0.1:47638:8080` publishes it on this machine only.

For settings such as `ORIGINS`, add `--env-file ~/.grodt/grodt.env`.

The same as one Compose service, for those who run their services that way; this is an example, not a supported install:

```yaml
services:
  grodt:
    image: ghcr.io/grodt-app/grodt
    restart: unless-stopped
    read_only: true
    tmpfs: [/tmp]
    ports: ["47638:8080"]
    volumes: [grodt:/data]
    # env_file: [/home/<you>/.grodt/grodt.env]

volumes:
  grodt:
```

### Where the volume may live

The volume must be on a local Linux disk. SQLite's locks and the WAL's shared memory are not reliable on a network share
(NFS, SMB), nor in a folder of a macOS or Windows host bind-mounted into Docker Desktop. Use the named volume.

### The binary, without Docker

The binary also runs on its own, for development: set `DATA_DIR` to a folder, and run `grodt serve`. That is not a
supported install: a plugin then runs as your own user, with your files.

### Building the image yourself

With a checkout of this repository, `make image` builds the image `localhost/grodt-app/grodt:dev` for this machine's platform.
Install it with `docker run --rm localhost/grodt-app/grodt:dev install | GRODT_IMAGE=localhost/grodt-app/grodt GRODT_VERSION=dev sh`.

## First start

The install script printed the addresses with a **setup code**: open either, and the code is filled in. By hand, the
code is in the log, which every start prints while no user exists:

```sh
docker logs grodt
```

Or ask for a new one: `docker exec grodt grodt setup-code`.

```text
No user exists yet. Open Grodt in a browser and create the first user with this code.
Only the newest code printed works.

    Setup code: …
```

Open `http://<the server's address>:47638` in a browser. Grodt shows "Welcome": type the setup code, a username and a
password (twice) and press "Create user". This first user is just the first user.
Every user manages plugins and backups for the server. Then choose your home currency, time zone and number format, and you are in.

- Only the newest code works. A restart prints a new one: `docker restart grodt`, then read the log again.
- Once the first user exists, no code is printed and the setup is closed.
- Without a browser, create the first user on the command line instead; it asks for the password twice:
  `docker exec grodt grodt create-user <username>`.
- Further users: create each with `docker exec grodt grodt create-user <username>`. A forgotten password:
  `docker exec grodt grodt reset-password <username>`, which also logs that user out everywhere.

Grodt serves plain HTTP. On the home network that is all it needs. For HTTPS, or to reach it from outside,
put a proxy in front ([HTTPS through a proxy](#https-through-a-proxy)).

## Plugins

Grodt's core keeps the ledger: accounts, portfolios, transactions, equities and exchange rates. Everything else comes
from plugins: equity prices from a market-data provider, Hungarian government bonds, TBSZ accounts, backup
destinations. Each plugin lives in its own repository (`grodt-app/plugin-<id>`), and its `README.md` there says what it
does and what it needs.

**Official plugins.** Official plugins are published by the grodt-app organisation; install them on the Plugins page by their repository name.

- [`grodt-app/plugin-yahoo`](https://github.com/grodt-app/plugin-yahoo): equity prices from Yahoo Finance, no key needed.
- [`grodt-app/plugin-alphavantage`](https://github.com/grodt-app/plugin-alphavantage): equity prices from Alpha Vantage, with your own key.
- [`grodt-app/plugin-mak`](https://github.com/grodt-app/plugin-mak): Hungarian government bonds (MÁK).
- [`grodt-app/plugin-tbsz`](https://github.com/grodt-app/plugin-tbsz): Hungarian TBSZ accounts.
- [`grodt-app/plugin-s3`](https://github.com/grodt-app/plugin-s3): backup copies to Cloudflare R2 or any S3-compatible storage.

Official means published by the grodt-app organisation; any other plugin is someone else's code, which Grodt runs with the same access.

**Install.** Open Settings → Plugins → **Browse plugins**. It lists the plugins on GitHub whose repositories are tagged
`grodt-plugin`, grouped by what they add, with a search. Tap one for its page: what it adds, its version (the newest;
tap it for another, or a pre-release) and its release notes. Press **Install**: it is installed and enabled at once,
with no password. A plugin that is not listed is found with **From a GitHub address**: type `owner/repo` or its
github.com address; for a private repository, a token row appears
([A token for a private repository](#a-token-for-a-private-repository)).

A plugin runs once it is enabled, which installing does for the user who installs it:

- a plugin that serves the whole installation (a market-data provider, a backup destination) is enabled once by a
  user, for everyone;
- any other plugin is enabled by each user for themselves.

Enabling (the plugin's page → **Enable**) shows what the plugin may do and asks you to confirm that you trust it. Once
enabled, its state in the Plugins list is "Running", and Grodt's log says `started a plugin plugin=<id>`; one that fails
says "Could not start" with why ([troubleshooting](#logs-health-and-troubleshooting)). A plugin with settings, such as
a key or a folder, shows "Needs setup" until a user fills them in on its page, under Settings; how often it may
call each outside service is under Outside services there. Plugins are trusted code with the rights of Grodt's user,
so install only plugins you trust. A plugin's process gets only `PATH`, `TMPDIR`, its own folder as
`HOME`, `GRODT_PLUGIN_ID` and `GRODT_PLUGIN_DIR`: never another variable of Grodt's.

**Market data.** Settings → Market data lists the enabled market-data providers in the order equity search asks them;
a user changes the order there, and sets a provider code for an equity no provider finds.

**Update.** Once a day, at 04:30 UTC, Grodt checks each installed plugin's repository for a newer release, and the
Plugins list marks the plugin "Update"; **Check for updates**, in the list's "more" menu, checks at once. On the
plugin's page, **Update to vX.Y.Z** shows what the newest version asks for beyond the old one, and its release notes;
About → Version offers the other newer versions and pre-releases. Only newer versions can be installed; to go back,
restore the backup made before the update. A new version that asks for more waits until confirmed ("To confirm"), with
**Confirm** on its page. **GitHub token**, in the page's "more" menu, replaces or removes an install's token. A token
that stopped working shows as "Couldn't check for updates: GitHub refused the token." If the repository's name now
belongs to another repository on GitHub, Grodt refuses its updates and says so: remove the plugin, and install it again
from a repository you trust.

**Remove.** **Remove**, in the page's "more" menu, with your password: the plugin stops, and its code and token are gone.
What it stored stays, and comes back if you install it again and enable it, unless you tick **Also delete its data**:
then its documents, settings, secrets and every user's enabling are deleted too, after Grodt says how much and you type
the plugin's id. Instruments of its kinds and their transactions always stay.

**Where plugins live.** The plugin cache, `/data/plugins` in the image, in the data volume `grodt`. The database records
each install, so a backup brings them back: after a restore or on a new server, Grodt downloads each installed plugin
again within a few seconds. GitHub is needed only to install, update and refill an empty cache; a plugin Grodt cannot get
shows "Not available on this server: …" and is tried again every 5 minutes, while everything else runs.

### A token for a private repository

Only a plugin from a private repository needs a token; the official plugins are public. Such a repository needs a
fine-grained personal access token: GitHub → Settings → Developer settings → Personal
access tokens → Fine-grained tokens. Give it the resource owner, the account or organisation that owns the plugin
repositories; "Only select repositories", with the plugin repositories; and one permission, **Contents: Read-only**.
One token can serve several plugins: give it to each install.

Grodt keeps the token like a plugin's secret setting: never shown again, not encrypted in the database, in backups only
under the passphrase.

### The plugin folder, for development

With `PLUGINS_DIR` set, Grodt also reads plugins unpacked by hand there
(`tar -C plugins -xzf <id>-vX.Y.Z.tar.gz`), each `bin/<platform>` executable by everyone; replace the folder to update,
delete it to remove. The install script mounts only the data volume, so the folder goes on the `docker run` line, or in
the Compose example, read-only, with `PLUGINS_DIR` in the env file:

```sh
docker run -d --name grodt --restart unless-stopped --read-only --tmpfs /tmp \
  -p 47638:8080 -v grodt:/data -v ./plugins:/plugins:ro --env-file ./grodt.env ghcr.io/grodt-app/grodt
```

A plugin id in both the folder and the cache runs neither: "Installed twice: remove one."

## Stock splits

Grodt applies a stock split on its own when a market-data provider reports it with a clear ratio, such as 10:1, 3:2 or 1:8. A split is a fact about the instrument, shared by every user; your trades keep the number and price you entered.

**When Grodt asks.** For an unclear ratio, such as 1281:1000, Grodt asks **"What happened to your shares?"** Choose:

- **The number didn't change** — not a split of your shares, such as a spin-off;
- **It changed by this ratio** — apply the ratio that is shown;
- **It changed by another ratio** — enter the ratio, new units to old.

The first answer counts for everybody, and any user can correct it. Nothing is multiplied until the question is answered.

**"Check split".** Before applying a split, Grodt looks at your own trades. If they seem to include it already (they were typed on the new scale, the new shares were recorded as a buy at price 0 close to the date, or for a split that leaves fewer shares the shares that went away were recorded as a sale at price 0, or applying the split would take a position below zero), the holding shows **"Check split"** and is valued on the scale your transactions are on. It still counts for every other user. When the trades already include the split, there are two ways out:

- **Correct them** (or **Remove that buy** / **Remove that sale**) — trades entered already adjusted get their original number and price back, and the amount paid stays; a buy at price 0 for the new shares is deleted, and so is a sale at price 0 for the shares that went away when a split leaves fewer shares.
- **They are right as entered** — keep them as they are and let the split apply.

When counting the split would leave fewer shares than were sold later, neither helps: check the trades, or correct the split's date or ratio.

**Adding a split by hand.** When no enabled market-data plugin reports splits for an instrument, open its Holding screen, open the menu and choose **"Add a split"**. Enter the date and the ratio, new units to old units. You can correct or remove a split there too. A split a user set is never overwritten by a provider, and a removed one is not brought back.

**Entering trades.** Enter each trade as it happened, with the number and price of that day. Do not record the new shares from a split as a buy, at price 0 or otherwise, nor, for a split that leaves fewer shares, the shares that went away as a sale at price 0; the fix deletes such a buy or sale. If a reverse split leaves a fraction and the broker pays cash for it, record that cash as a sale of the fractional shares.

## Backups

A backup is one file, `grodt-backup-<UTC time>.db.gz`: a gzipped copy of the database, taken consistently while Grodt
keeps running, with the transient tables (sessions, rate counters, the setup code, job runs) cleared, and the version
that made it and when. It holds every user's data, their password hashes, and every plugin's settings,
secrets included. A backup made by a newer Grodt is refused.

### The defaults and the Backups screen

On a fresh install Grodt backs up **daily at 03:30**, in the first user's time zone, to the **local folder**,
`/data/backups` in the data volume `grodt`, and keeps the newest **7** there. Nothing needs setting up. A backup whose
time passed while Grodt was not running is taken once when it starts, so the first start already takes one.

A user changes this under Settings → Backups:

- **Schedule:** on or off, daily or weekly on a weekday, the time and the time zone. Off, Grodt backs up only on
  "Run now".
- **Destinations:** each with its state (Ready, Needs setup, Not running, Folder not writable), whether it takes backups,
  how many it keeps (1 to 365; Grodt only ever deletes its own `grodt-backup-` files), "Test", and its newest files.
- **Run now** takes a backup at once; the run then shows under **Runs**, with each destination's result.
- **Encryption:** the passphrase, below.

A backup that failed shows on the Backups screen, on Settings → Data and jobs, and in `/api/v1/health`
(`failedJobs`).

### The passphrase

Without a passphrase, backups are plain `.db.gz` files. That is fine for the local folder, which is on the server that
already holds the database. A backup without a passphrase holds no secret setting: set each
again after restoring it.

Grodt generates the passphrase: Settings → Backups → Encryption → "Generate passphrase", with your own password. It is
10 random words joined by hyphens, such as `final-unable-salt-dice-grass-smile-space-kind-nature-term`.

- **The emergency kit.** Grodt shows the passphrase once, in the emergency kit: a short text with the passphrase, when
  it was generated, and the commands to restore with it, with Grodt or with `age`. Copy it into your password manager,
  or download it (`grodt-backup-emergency-kit.txt`) and print it, away from the server. "I saved it, back up now" is
  enabled once you have copied or downloaded it: only then does the passphrase take effect, and a backup encrypted with
  it starts. Cancel, and nothing changes.
- Every backup from then on is encrypted with [age](https://age-encryption.org) and named `….db.gz.age`.
- **A passphrase is required before any destination off this server can be turned on.** A backup holds password
  hashes and plugins' secrets, such as the destination's own keys, so it never leaves the server readable.
- **Once set, a passphrase can only be regenerated, never removed.** "Regenerate passphrase" warns first, then works as
  above. A new passphrase applies to new backups only: older files still open only with the passphrase they were made
  with, so keep each kit as long as you keep its backups.
- **A lost passphrase means lost backups.** Grodt cannot recover it or show it again, and the database keeps only the
  current one.
- Without Grodt, `age -d -o backup.db.gz grodt-backup-….db.gz.age` opens one with the passphrase, and
  `gunzip backup.db.gz` gives the database.

### Copies off this server

Any other destination is a plugin's: a plugin that declares a backup destination (such as `plugin-s3`, below, or one
for a NAS or anything else its author wrote; see the plugin's README) adds it to the Backups screen once a user has enabled it and
filled in its settings on the Plugins page. Then:

1. generate a passphrase, if none is set ([The passphrase](#the-passphrase));
2. press "Test" on the destination: it stores, lists, gets back and deletes a small test file, and says which step
   failed;
3. turn it on, with its keep count, and save.

Each run then stores the same file in every destination that is on. A destination that fails does not stop the others;
the run is retried later, only for the destinations that did not take the file.

**S3-compatible storage** (Cloudflare R2, Amazon S3, Backblaze B2, Hetzner, Wasabi, MinIO and others): install the
plugin `plugin-s3` from its repository on the Plugins page ([Plugins](#plugins)), enable it, and set its Bucket
URL (the bucket's S3 API address, such as `https://<account id>.r2.cloudflarestorage.com/<bucket>` for R2), the
access key ID and secret access key of a key limited to that bucket, and a region only if the provider needs one.
Its README has a short section per provider.

Without such a plugin, download a backup on the Backups screen ("Download a backup", with your password), or copy it
on the server with `docker cp grodt:/data/backups/<file> .`.

### Restore

`grodt restore` puts one backup file in place of the database, `grodt.db`, in the data folder, with the server stopped. It holds the data folder's lock, so it refuses while a server runs: `a Grodt server is running on this data:
stop the server first`.

**Replacing the current database** (a mistaken delete, a bad update):

```sh
docker stop grodt
docker run --rm -it -v grodt:/data -v "$PWD:/restore:ro" ghcr.io/grodt-app/grodt restore --replace /restore/<file>
docker start grodt
```

A file that is in the volume already:

```sh
docker run --rm -it -v grodt:/data ghcr.io/grodt-app/grodt restore --replace /data/backups/<file>
```

- `--replace` is needed when a database exists, and asks you to type `replace`; `--yes` skips that question, for
  scripts.
- `--unencrypted` restores a backup that is not encrypted over a database that has a passphrase. Without it restore
  refuses, changing nothing: someone who can write to where backups are kept could have put a plain backup there,
  made by a server they control. `--yes` does not stand in for it. A sealed backup, or a database with no passphrase,
  needs no flag.
- An encrypted backup (`….db.gz.age`) is opened first with the passphrase stored in the database it restores into, when
  there is one (only with `--replace`), and restore says "Opened with the passphrase stored in this database."
  Otherwise, or when that one does not open it, restore asks for the passphrase, without echo. A wrong one says
  "Wrong passphrase, or not a Grodt backup." and changes nothing.
- Without a terminal, such as in a script, `restore` reads its answers from standard input, one line each, with no
  prompt: the passphrase first (for an encrypted backup), then `replace` (for `--replace` without `--yes`). Give
  `docker run` `-i`, so that it passes standard input through:
  `printf '%s\nreplace\n' "$PASSPHRASE" | docker run --rm -i -v grodt:/data ghcr.io/grodt-app/grodt restore --replace /data/backups/<file>`,
  or with `--yes`, the passphrase alone. For an encrypted backup it always reads the passphrase line, even when the
  stored passphrase opens the file, so that a script works either way.
- It prints the backup's version and time. Every user logs in again: sessions are in no backup.
- It refuses, changing nothing: a file that is not a Grodt database; a backup made by a newer Grodt than this image,
  naming its newest migration (run that version or later); and a database that exists, without `--replace`.
- The backup's own settings come back with it, the backup schedule and passphrase included. A backup made before a
  regenerate brings back its older passphrase, and restore says so: new backups are then encrypted with that one. A
  backup made with no passphrase brings back none: restore says so, and Settings → Backups shows a notice, with "Not
  encrypted" beside Backups on Settings, until you generate a passphrase. After a restore, check Settings → Backups.

**After a lost disk,** on a new machine or a new disk:

1. Install as in [Install](#install): the script starts a new, empty Grodt.
2. `docker stop grodt`
3. `docker run --rm -it -v grodt:/data -v "$PWD:/restore:ro" ghcr.io/grodt-app/grodt restore --replace /restore/<file>`
   with `--yes` instead of the question.
4. `docker start grodt`

Your plugins come back from GitHub by themselves once Grodt starts.
A file kept in a bucket or elsewhere is fetched with that place's own tools first (its web console, `rclone`, `scp`);
`grodt restore` reads only a file on the server.

## Updates

**From the app.** Settings → Version checks for a newer release when it opens and shows one line: up to date, or the newer version
with **Update & restart** and a link to its release notes. Pressing it: the updater downloads that version, replaces the container with the
same settings, and waits up to a minute for it to be healthy; the page shows "Updating to vX.Y.Z…" and reloads. If the new version does
not become healthy, the updater restores the backup taken before migrating and starts the old version again, and the page says so with its
logs. The updater also checks at its start and once a day.

**The updater.** The container `grodt-updater` (`<name>-updater` when `GRODT_NAME` is set) runs the same image with `grodt updater` and alone
holds the Docker socket. It can do nothing but update Grodt to an official release. To leave it out, set `GRODT_UPDATER=off` before the install line or in `grodt.env`, then run the
line again.

**Docker Compose.** A Grodt started by Compose is updated with `docker compose pull && docker compose up -d`; the Version page says so.

**From the command line.** Migrations run at start, so an update is: back up, run the line again, check.

1. Grodt backs itself up before it migrates: when a new version starts on an older database, it first writes
   `grodt-backup-<time>-before-<version>.db.gz` (`.age` with a passphrase) to the local folder; if that fails, it stops
   without migrating. **Going back** restores that file.
2. Read the release's notes on the repository's Releases page.
3. Run the install line again, with the version to update to if you want to pin it:
   `docker run --rm -q --pull always ghcr.io/grodt-app/grodt:<version> install | sh`. It pulls the image, removes the
   old container and starts the new one on the same volume, same port and same env file.
4. Check: `docker ps` shows the container `healthy`, and Settings → Server → Version shows the new version.

A plugin needs nothing at a core update: plugins are updated on the Plugins page, not with Grodt. A plugin that needs a
newer Grodt says so in its README.

**Going back.** Migrations only go forward, and a Grodt refuses data a newer Grodt migrated. To go back, stop the container (`docker stop grodt`), restore the backup of step 1 with the old version's image, `docker run --rm -it -v grodt:/data ghcr.io/grodt-app/grodt:<the old version> restore --replace /data/backups/grodt-backup-<time>-before-<version>.db.gz` ([Restore](#restore)), then install the old version: `… | GRODT_VERSION=<the old version> sh`. What was entered since that backup is lost.

## HTTPS through a proxy

Grodt serves plain HTTP only. For HTTPS, or to reach Grodt from outside the home, put a reverse proxy or a
tunnel in front of it (Caddy, nginx, Traefik, a Cloudflare Tunnel, …) that forwards to Grodt's port. How to run the
proxy is its own documentation's; Grodt needs two settings, both in the env file, `~/.grodt/grodt.env`:

- **`TRUSTED_PROXIES`:** the addresses or CIDR ranges of the proxies in front of Grodt, comma-separated, as Grodt sees
  them connect. Only from those does Grodt believe `X-Forwarded-For` (the client's address, for the login rate limit)
  and `X-Forwarded-Proto` (`https` marks the session cookie `Secure`). The proxy must set both.
  - A proxy in another container on the same Docker network connects from that container's address; a proxy on the
    host connects through the published port, from that network's gateway. `docker network inspect <network> --format
    '{{range .IPAM.Config}}{{.Subnet}}{{end}}'` prints the network's range. Give the proxy's own address, for example
    `TRUSTED_PROXIES=172.17.0.5`: trust only the proxy's address, since a range trusts every container on that network.
  - Without it, Grodt counts every login attempt as the proxy's, and never marks the cookie `Secure`.
- **`ORIGINS`:** other origins whose pages may write to Grodt, comma-separated, such as
  `ORIGINS=https://grodt.example.com`. Grodt refuses a write from a page of another origin
  (403 `bad_origin`, "This request came from a page the server does not trust."). Current browsers tell Grodt that its
  own page is its own, so behind a proxy this is usually not needed. Set it to the address you open Grodt at if writes
  are refused, such as from an older browser behind a proxy that rewrites the `Host` header. Grodt also refuses, with
  421, a request whose `Host` is a domain name it doesn't know. It knows IP addresses, names without a dot, names
  ending in `.local` or `.localhost`, the hosts in `ORIGINS`, and any name a request comes through `TRUSTED_PROXIES`
  with. To reach it by another name, add that name to `ORIGINS`.

Then run the install line again to apply them. With the proxy on the same machine, install with
`GRODT_PORT=127.0.0.1:47638`, so that nothing reaches Grodt around the proxy.

## What Grodt contacts

Grodt sends no usage data anywhere. The core connects only to: GitHub (`api.github.com` and `github.com`), to list
and download plugin releases and their notes; `api.frankfurter.dev`, once a day, for exchange rates; and, through the
updater, `ghcr.io`, at its start and once a day, to find a newer Grodt. Each plugin connects to its own service
(a market-data provider, a bond issuer, a storage bucket): its README says which.

## Every setting

### The install script's variables

| Variable | Default | What it does |
|---|---|---|
| `GRODT_PORT` | `47638`, or the existing container's published port | Where the script publishes Grodt: a port, on every interface, or an address and port such as `127.0.0.1:47638`. |
| `GRODT_NAME` | `grodt` | The container's name, and the name of its volume. |
| `GRODT_IMAGE` | `ghcr.io/grodt-app/grodt` | The image's name, such as `localhost/grodt-app/grodt` for one built with `make image`. |
| `GRODT_VERSION` | the image's own version | The tag of the image to install or update to. |
| `GRODT_UPDATER` | `on` | `off` leaves the updater container out; read from the environment, else from `grodt.env`. |

### Environment variables of `grodt`

The image sets `HOST`, `PORT` and `DATA_DIR`. An empty variable counts as unset.

| Variable | Default (binary) | In the image | What it does |
|---|---|---|---|
| `DATA_DIR` | `data` beside the binary | `/data` | The data folder: `grodt.db` with its `-wal` and `-shm` files, `grodt.lock`, `plugins/` and `backups/`. One server per folder. |
| `HOST` | `127.0.0.1` | `0.0.0.0` | The address Grodt listens on. |
| `PORT` | `8080` | `8080` | The port Grodt listens on. `0` takes a free one, named in the log line "listening" (and `grodt health` cannot find it then). |
| `ORIGINS` | none | | Other allowed origins, comma-separated ([HTTPS through a proxy](#https-through-a-proxy)). |
| `TRUSTED_PROXIES` | none | | Addresses or CIDR ranges of the proxies in front, comma-separated, whose `X-Forwarded-For` and `X-Forwarded-Proto` are believed. A value that is neither stops the start, saying so. |
| `PLUGINS_DIR` | none | none | The plugin folder, for development: one folder per plugin, with its `grodt-plugin.yaml` (or its `manifest.json`, for a plugin built before it). Read only when set. |
| `PLUGIN_CACHE_DIR` | `plugins` in the data folder | `/data/plugins` | The plugin cache, where Grodt keeps the plugins installed on its Plugins page; must be writable by Grodt's user. |
| `BACKUP_DIR` | `backups` in the data folder | `/data/backups` | The local folder backups are stored in; must be writable by Grodt's user. |
| `LOG_LEVEL` | `info` (`warn` for `health`, `create-user`, `reset-password`, `create-instrument`, `restore`, `install` and `setup-code`) | | `debug`, `info`, `warn` or `error`. `debug` also logs every line a plugin writes to its standard error. |
| `TMPDIR` | `/tmp` | `/tmp`, a tmpfs | Where a plugin process writes its temporary files; a plugin process gets the same. |
| `PATH` | the system's | | Passed to every plugin process. |
| `UPDATER_DIR` | `/updater` | `/updater` | The folder of the updater's socket and status, shared by Grodt and the updater container. |
| `UPDATER_NAME` | `GRODT_NAME` + `-updater` | | The updater's own container, which it replaces after an update (only `grodt updater`). |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | same | The Docker Engine socket the updater uses (only `grodt updater` reads it). |
| `DOCKER_CONFIG_FILE` | `/docker-config/config.json` | same | A Docker login the updater reads registry credentials from, mounted read-only when the host has one; only needed for an image in a private registry (only `grodt updater`). |

`DATABASE_URL`, which older versions read for PostgreSQL, is no longer read: `serve` logs a warning when it is set.

For tests only, never set on a real server: `GRODT_TEST_JOBS` (adds the acceptance tests' jobs and makes the scheduler
poll every second), `GRODT_TEST_FX_URL` (where the `fx` job fetches exchange rates instead of Frankfurter),
`GRODT_TEST_NOW` (the clock every handler and job reads, so that no test depends on the wall clock),
`GRODT_TEST_GITHUB_URL` (where installs
ask GitHub instead of api.github.com), `GRODT_TEST_REGISTRY_URL` (the container registry the updater reads tags
from, instead of the image's own), `GRODT_TEST_FAST_INSTALLS` (set to `1`, makes the plugin cache's install loop
sync every half second, retry after two seconds and settle a folder for two seconds) and `GRODT_TEST_MIGRATE_UP_TO`
(migrates only up to the named migration file). See `acceptance/README.md`.

## Every command

Run each in the running container as `docker exec grodt grodt <command> …`: `setup-code`, `create-user`,
`reset-password` and `create-instrument` run beside a running server. `grodt migrate` and `grodt restore` need it
stopped, or they refuse; run them in a one-off container instead: `docker stop grodt`,
`docker run --rm -it -v grodt:/data ghcr.io/grodt-app/grodt <command> …`, then `docker start grodt`. `grodt demo`
runs on its own new temporary folder, so run it with `docker run` instead of `docker exec`.
Without Docker, run `grodt <command> …` with the [settings](#environment-variables-of-grodt) in the environment.

| Command | What it does |
|---|---|
| `grodt serve` | Runs the server: applies missing migrations, prints a setup code while no user exists, runs the jobs and the enabled plugins, and answers HTTP. It holds the data folder's lock, so a second one fails with `another Grodt is already running on this data (<DATA_DIR>)`. SIGINT or SIGTERM stops it cleanly: it stops accepting requests, waits up to 10 s for the ones running, ends the jobs and the plugin processes, and closes the database. The image's default command. |
| `grodt demo` | Starts Grodt on a new temporary folder with a made-up household's three years of data, to try it: sign in as demo with the password demo-grodt. Nothing is kept: the folder is removed when it stops. Run it in a one-off container with `docker run --rm -p 8080:8080 ghcr.io/grodt-app/grodt demo`. |
| `grodt migrate` | Applies missing migrations and exits. `serve` does this by itself; refuses while a server runs. |
| `grodt health` | Asks the server on `HOST` and `PORT` (`127.0.0.1` for `0.0.0.0`) for `/api/v1/health` and exits non-zero unless it answers 200. The image's health check. |
| `grodt install` | Prints the install script with the image's version pinned. Needs no data folder. |
| `grodt setup-code` | Prints a new setup code while no user exists, and nothing otherwise. |
| `grodt create-user <username>` | Creates a user (the first ends the setup code). Asks for the password twice without echo, or reads it as one line of standard input when that is not a terminal. |
| `grodt reset-password <username>` | Sets a user's password, read the same way, and ends all their sessions. Capitals in the username do not matter. |
| `grodt restore [--replace] [--yes] [--unencrypted] <file>` | Restores a backup file ([Restore](#restore)); refuses while a server runs. |
| `grodt create-instrument <kind> <symbol> <exchange> <currency> <name>` | Creates a shared instrument and prints its id, for development and tests: such as an equity no market-data provider finds. `<exchange>` is a MIC code such as `XETR`, required for `equity`, or `''` for none. Users add equities from a search. |
| `grodt routes` | Prints every route of the HTTP API with who may call it. Needs no data folder. |
| `grodt updater` | Runs the updater (the `grodt-updater` container's command; see Updates). |
| `grodt rollback <version> <since>` | Restores the backup taken before a version migrated the data, if one was taken since a time; the updater runs it when an update fails. |

Any other command prints the usage and exits with 2.

## Logs, health and troubleshooting

- **Logs:** `docker logs -f grodt`. Each line is one event with its level and fields, such as
  `WARN a plugin could not start plugin=yahoo err=…`. `LOG_LEVEL=debug` in the env file, then the install line again,
  shows more.
- **Health:** `GET /api/v1/health` answers `200` with its counts, or `503 {"status":"database unreachable"}`.
  `failedJobs` counts jobs whose last run failed (a backup included), and `unavailablePlugins` installed plugins this
  server cannot run because its plugin cache does not hold them or could not fill them. The container's health check
  (`docker ps`) runs `grodt health`, which looks only at the 200: try `curl -s http://127.0.0.1:47638/api/v1/health` for
  the counts.
- **Version:** Settings → Server → Version, or `GET /api/v1/meta`.

| What you see | Why, and what to do |
|---|---|
| No setup code in the log | A user exists already: log in. While none does, `docker exec grodt grodt setup-code` prints a new one. Lost the user's password: `docker exec grodt grodt reset-password <username>`. |
| "This is not the newest setup code." | Grodt restarted and printed a new one: read the log again and use the last. |
| "another Grodt is already running on this data" | A second server was started on the same data folder: stop it first, or give this one its own folder, with `DATA_DIR`, or `GRODT_NAME` with the script. |
| Backups: "Folder not writable" | `/data/backups` is not Grodt's user's: `sudo chown 65532:65532 <folder>` on the host, when a folder is mounted in its place. |
| Install says "Not found, or the token cannot read it." | The repository name is wrong, or it is private: give a token with Contents: read on it. |
| A plugin: "Not available on this server: …" | This server could not download it (GitHub unreachable, the token refused): it tries again every 5 minutes; fix the token with GitHub token on its page. |
| Install says "No linux-arm64 binary in this release." | The plugin's release has no build for this server's platform: ask its author. |
| A plugin: "To confirm" | Its update asks for more than before: a user confirms it on its page; for a plugin each user enables, each of them confirms it. |
| A plugin: "Needs setup" | A setting it requires is unset: Settings → Plugins → the plugin → Settings. |
| Writes fail with 403 `bad_origin` behind a proxy | Set `ORIGINS` ([HTTPS through a proxy](#https-through-a-proxy)). |
| `restore`: "a Grodt server is running on this data: stop the server first" | Stop the container (`docker stop grodt`), restore, then start it again. |
| `restore`: "permission denied" opening the file | The container's user cannot read it: `chmod a+r <file>` first; `docker cp` gives it to root. |
| `restore`: "no such file or directory" | The path is the container's, `/restore/<file>` or `/data/backups/<file>`. |
| `docker pull` fails with "denied" or "unauthorized" from `ghcr.io` | The image is public; an old or expired login to `ghcr.io` can still be refused: `docker logout ghcr.io`, then run the line again. |
| `docker pull` fails with "manifest unknown" | `GRODT_VERSION` names no published version: use one from the Releases page, without the `v`. |
| The install line prints "unknown shorthand flag: 'q' in -q" | This Docker is older than 23: install a current one from docker.com, then run the line again. |
