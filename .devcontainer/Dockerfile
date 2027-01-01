# The dev container: a Linux shell with the pinned Go, Node, the Docker CLI and Playwright's Chromium, in
# which the four checks run as on a Linux machine. `make shell` builds it for this machine's user and opens it;
# devcontainer.json uses the same image. The build context is the repository, of which it copies only what it reads.

FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS go

# Only the client and its compose and buildx plugins, which talk to the host's Docker through its mounted socket.
FROM docker:29.8.2-cli@sha256:35cfcf893c20f2931f4909151b5407aaaeab711277de7ce8b8f521f095d54c32 AS docker

# Debian, not Alpine: Playwright's Chromium needs glibc.
FROM node:24.22.3-trixie-slim@sha256:af02d57b57719b9657a45199a79264a9437940cd55b3c7b3fc99615654f124a0
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git less make procps \
    && rm -rf /var/lib/apt/lists/*
COPY --from=go /usr/local/go /usr/local/go
COPY --from=docker /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker /usr/local/libexec/docker/cli-plugins /usr/local/libexec/docker/cli-plugins

# The user, dev, has the uid and gid of the host's user (make dev-image passes them), so that what it writes into the
# mounted checkout belongs to that user on Linux. It is not root, as the acceptance tests of file permissions need.
# The image's own user node would hold uid 1000, the usual first user on Linux.
ARG UID=1000 GID=1000
RUN userdel --remove node \
    && { getent group "$GID" >/dev/null || groupadd --gid "$GID" dev; } \
    && useradd --create-home --uid "$UID" --gid "$GID" --shell /bin/bash dev \
    && mkdir -p /home/dev/.cache /ms-playwright \
    && chown dev: /home/dev/.cache /ms-playwright

# GOTOOLCHAIN=local: Go never fetches another version; the check below fails the build instead.
# The caches are in /home/dev/.cache, a named volume, so that a second start is fast.
# TMPDIR is the Docker host's /var/tmp, mounted at the same path (see entrypoint.sh).
ENV PATH=/home/dev/go/bin:/usr/local/go/bin:$PATH \
    GOTOOLCHAIN=local \
    GOPATH=/home/dev/go \
    GOMODCACHE=/home/dev/.cache/go-mod \
    GOCACHE=/home/dev/.cache/go-build \
    npm_config_cache=/home/dev/.cache/npm \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright \
    TMPDIR=/var/tmp

# Chromium and its system libraries, at the Playwright version web/package-lock.json pins, as `make acceptance` would
# install it; so that it finds it already there, the folder belongs to dev.
COPY web/package-lock.json /usr/local/share/grodt/
RUN version="$(node -p 'require("/usr/local/share/grodt/package-lock.json").packages["node_modules/playwright"].version')" \
    && npm_config_cache=/root/.npm npx --yes "playwright@$version" install --with-deps chromium \
    && chown -R dev: /ms-playwright \
    && rm -rf /root/.npm /var/lib/apt/lists/*

# The image's Go and Node must be those of go.mod and .nvmrc; when either changes, change the tags above with it.
# Last, because go.mod changes often.
COPY go.mod .nvmrc /usr/local/share/grodt/
RUN want_go="go$(sed -n 's/^go //p' /usr/local/share/grodt/go.mod)" want_node="v$(cat /usr/local/share/grodt/.nvmrc)" \
    && { [ "$(go env GOVERSION)" = "$want_go" ] || { echo "the dev image has $(go env GOVERSION), go.mod wants $want_go"; exit 1; }; } \
    && { [ "$(node --version)" = "$want_node" ] || { echo "the dev image has Node $(node --version), .nvmrc wants $want_node"; exit 1; }; }

COPY .devcontainer/entrypoint.sh /usr/local/bin/grodt-dev-entrypoint
ENTRYPOINT ["grodt-dev-entrypoint"]
# Waits, for an editor that attaches to the container; make shell runs bash instead.
CMD ["sleep", "infinity"]
