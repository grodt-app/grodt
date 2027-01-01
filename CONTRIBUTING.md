# Contributing

## Bugs and ideas

Bugs and ideas go in GitHub issues; the bug form asks for the versions.

## Pull requests

Pull requests are welcome: send a small fix directly, and send anything bigger after an issue agreeing on it, so no
one's work is wasted.

See [AGENTS.md](AGENTS.md) for the setup: the dev container, `make shell` and `make hooks` once. Before a pull request,
`make lint` and `make test` pass in the dev container, and `make acceptance` too for the changes AGENTS.md lists.
Follow AGENTS.md's Rules and the names in [GLOSSARY.md](GLOSSARY.md).

CI must pass and the maintainer reviews every pull request. Contributions are under the repository's licenses:
Apache 2.0, and the SDK in `sdk/` MIT.

Security issues go by [SECURITY.md](SECURITY.md), not as issues.
