# Grodt

Grodt is a self-hosted portfolio tracker for a household. It keeps your brokerages, accounts, portfolios and every
transaction, and shows what you hold, what it is worth and how it has done, in your own currency, with exact decimals
throughout. It runs on a small server at home, such as a Raspberry Pi, as one container with its data in one volume, and
serves its web app to every device on your network. Each member of the household has their own login and their own
data.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-dark.png">
  <img alt="Grodt's Home: the long-term total and its chart, this month's plan and each year so far" src="docs/screenshots/home-light.png">
</picture>

Grodt's core keeps the ledger. Everything else comes from plugins, which anyone can write and a user installs from
their GitHub releases on the Plugins page: equity prices from a market-data provider, Hungarian government bonds, TBSZ
accounts, backup destinations. Grodt backs itself up every night to a folder on the server, encrypted with a passphrase
if you set one. The plugin `plugin-s3` copies them to Cloudflare R2 or any S3-compatible storage.

## Quick start

To try it first, with a made-up household's data that is thrown away when it stops:

```sh
docker run --rm -p 8080:8080 ghcr.io/grodt-app/grodt demo
```

Open http://localhost:8080 and sign in as `demo` with the password `demo-grodt`. To install it for real:

On a 64-bit Linux machine with Docker 23 or later:

```sh
docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh
```

Then open the address it prints, with a setup code filled in, and create the first user. Grodt's
data is in the Docker volume `grodt`; the run guide says how to run it on another port, update it and every other
setting.

Then install plugins, check the backups and, if you want HTTPS, put a proxy in front: the run guide says how.

## Screenshots

From `grodt demo`'s made-up household.

**Wealth**: every portfolio and brokerage, and how the total has done.
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/wealth-dark.png">
  <img alt="Grodt's Wealth screen" src="docs/screenshots/wealth-light.png">
</picture>

**Holdings**: what you hold, what it is worth and how it has done.
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/holdings-dark.png">
  <img alt="Grodt's Holdings screen" src="docs/screenshots/holdings-light.png">
</picture>

**Plan**: how much you mean to invest, in which portfolio and how often.
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/plan-dark.png">
  <img alt="Grodt's Plan screen" src="docs/screenshots/plan-light.png">
</picture>

## Plugins

Official plugins are published by the grodt-app organisation; install them on the Plugins page by their repository name.

- [`grodt-app/plugin-yahoo`](https://github.com/grodt-app/plugin-yahoo): equity prices from Yahoo Finance, no key needed.
- [`grodt-app/plugin-alphavantage`](https://github.com/grodt-app/plugin-alphavantage): equity prices from Alpha Vantage, with your own key.
- [`grodt-app/plugin-mak`](https://github.com/grodt-app/plugin-mak): Hungarian government bonds (MÁK).
- [`grodt-app/plugin-tbsz`](https://github.com/grodt-app/plugin-tbsz): Hungarian TBSZ accounts.
- [`grodt-app/plugin-s3`](https://github.com/grodt-app/plugin-s3): backup copies to Cloudflare R2 or any S3-compatible storage.

## Documentation

- [`docs/running.md`](docs/running.md), the run guide: install, first start, plugins, backups and restore, updates,
  HTTPS through a proxy, every setting and command, logs and troubleshooting.
- [`sdk/GUIDE.md`](sdk/GUIDE.md), the plugin guide: writing, building and releasing a plugin with the SDK.
- [`CHANGELOG.md`](CHANGELOG.md): what changed in each release.
- [`CONTRIBUTING.md`](CONTRIBUTING.md): working on Grodt.
- [`AGENTS.md`](AGENTS.md): the layout, `make` targets and rules, for people and coding agents.
- [`SECURITY.md`](SECURITY.md): reporting a vulnerability.
- [`DESIGN.md`](DESIGN.md): how the web app looks.
- [`GLOSSARY.md`](GLOSSARY.md): the names Grodt uses.

## License

Grodt is under the Apache License 2.0: see [LICENSE](LICENSE) and [NOTICE](NOTICE). The plugin SDK in `sdk/` is under
the MIT License ([sdk/LICENSE](sdk/LICENSE)), so a plugin may use any license.
