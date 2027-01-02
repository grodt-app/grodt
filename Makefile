VERSION ?= $(shell git describe --tags --exclude 'sdk/*' --always --dirty 2>/dev/null || echo dev)
LDFLAGS = -ldflags "-X main.version=$(VERSION)"
WEB_SOURCES = $(shell find web/src web/public -type f) web/index.html web/vite.config.ts web/tsconfig.json $(shell find web/piggybank -type f -not -path '*/node_modules/*')
# The SDK is its own module (sdk/go.mod), reached from the core's module through its replace directive.
SDK_PACKAGES = github.com/grodt-app/grodt/sdk/...
UNIT_PACKAGES = $(shell go list ./... | grep -v /acceptance) $(SDK_PACKAGES)
# make dev's plugin folder, for development; the binary reads it only when set.
PLUGINS_DIR ?= $(CURDIR)/plugins
# make dev's plugin cache, where Grodt keeps the plugins installed on its Plugins page.
PLUGIN_CACHE_DIR ?= $(CURDIR)/plugin-cache
# Pinned here only (scripts/pre-commit reads it); go run builds it once into the Go cache, so there is nothing to install.
GITLEAKS = go run github.com/zricethezav/gitleaks/v8@v8.30.1
# Pinned and built by go run as gitleaks is, so nothing goes into go.mod; without cgo, so that it runs anywhere.
SQLC = CGO_ENABLED=0 go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
# The tag make image builds; docker run runs it with GRODT_IMAGE=localhost/grodt-app/grodt GRODT_VERSION=dev, its data in /data.
# Released images are built by .github/workflows/release.yml.
# localhost/: a name no registry serves, so install.sh's pull of it always fails and it runs this machine's copy.
IMAGE = localhost/grodt-app/grodt:dev
# The dev container (.devcontainer/): built for this machine's user, so never published.
DEV_IMAGE = grodt-app/grodt-dev
# The container's own web/node_modules, one volume per checkout: Linux's packages, beside the host's own.
DEV_WEB_VOLUME = grodt-dev-web-$(shell printf %s '$(CURDIR)' | cksum | cut -d' ' -f1)
# The git folder of a worktree lies outside it, so it is mounted too, at its own path.
DEV_GIT = $(shell git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)
# How the dev container runs; .devcontainer/devcontainer.json runs it the same way. The Docker host's network and
# process namespace, as on a Linux machine: the tests reach the containers they start on 127.0.0.1 and see their
# processes' pids, and make dev answers on the host. Paths given to docker run inside must be the same for the Docker
# host, so the checkout and /var/tmp, the container's TMPDIR, are mounted at their own paths.
DEV_RUN = --network host --pid host \
	--volume '$(CURDIR):$(CURDIR)' --workdir '$(CURDIR)' --env 'GRODT_CHECKOUT=$(CURDIR)' \
	$(if $(DEV_GIT),$(if $(filter $(CURDIR)/%,$(DEV_GIT)),,--volume '$(DEV_GIT):$(DEV_GIT)')) \
	--volume /var/run/docker.sock:/var/run/docker.sock --volume /var/tmp:/var/tmp \
	--volume grodt-dev-cache:/home/dev/.cache --volume '$(DEV_WEB_VOLUME):$(CURDIR)/web/node_modules'

.PHONY: build dev catalogue lint test acceptance image acceptance-image screenshots secrets hooks types tokens components sqlc dev-image shell

build: web/dist/index.html
	go build $(LDFLAGS) -o bin/grodt ./cmd/grodt

# Serves on http://127.0.0.1:58080, with the data in /var/tmp/grodt-dev, the dev container's own disk: delete that
# folder for a fresh start. It sets PLUGINS_DIR to plugins/ and PLUGIN_CACHE_DIR to plugin-cache/ in the checkout.
# Migrations run at start; while no user exists, every start prints a new setup code for onboarding, and only the
# newest works.
dev: web/dist/index.html
	DATA_DIR=/var/tmp/grodt-dev PLUGINS_DIR='$(PLUGINS_DIR)' PLUGIN_CACHE_DIR='$(PLUGIN_CACHE_DIR)' PORT=58080 go run $(LDFLAGS) ./cmd/grodt serve

# Serves PiggyBank's catalogue on http://127.0.0.1:58081: every component's examples, in light and dark. Dev only: never in web/dist.
catalogue: web/node_modules/.package-lock.json
	cd web && npm run catalogue

lint: web/dist/index.html
	@test -z "$$(gofmt -l cmd internal acceptance sdk web/*.go)" || { gofmt -l cmd internal acceptance sdk web/*.go; echo "gofmt: the files above need formatting"; exit 1; }
	go vet ./... $(SDK_PACKAGES)
	$(SQLC) diff
	go tool staticcheck ./... $(SDK_PACKAGES)
	go mod tidy -diff
	cd sdk && go mod tidy -diff
	cd acceptance/testdata/probe && go mod tidy -diff
	cd web && npm run lint

# Each test gets a temporary data folder of its own. -p 4: the in-process API tests start a server per test,
# and more packages at a time than four run an 8 GB machine out of memory.
test: web/dist/index.html
	go test -p 4 $(UNIT_PACKAGES)
	cd web && npm test

# Acceptance tests start bin/grodt on fresh data folders, one per test, four at a time; see acceptance/README.md.
# -count=1: Go's test cache cannot see the binary or the data folder, so a cached pass would prove nothing.
acceptance: build
	cd web && npx playwright install chromium
	GRODT_BIN='$(CURDIR)/bin/grodt' go test -count=1 -timeout 30m -parallel 4 ./acceptance/...

# Builds the container image for this machine's platform (see Dockerfile).
image:
	docker build --load --build-arg VERSION=$(VERSION) -t $(IMAGE) .

# The acceptance tests against the image instead of bin/grodt (GRODT_IMAGE; see acceptance/README.md).
# The tests compile the server, which embeds web/dist.
acceptance-image: image web/dist/index.html
	cd web && npx playwright install chromium
	GRODT_IMAGE='$(IMAGE)' go test -count=1 -timeout 30m -parallel 4 ./acceptance/...

# Retakes the README's screenshots (docs/screenshots): the built web app on sample API answers, no server; in the dev container.
screenshots: web/dist/index.html
	cd web && npx playwright install chromium && npm run screenshots

# Builds the dev container's image for this machine's user (see .devcontainer/Dockerfile).
dev-image:
	docker build --load --build-arg UID=$$(id -u) --build-arg GID=$$(id -g) -f .devcontainer/Dockerfile -t $(DEV_IMAGE) .

# Opens a Linux shell in the dev container, in this checkout; `make shell CMD='make lint'` runs one command instead.
shell: dev-image
	@tty=; [ -t 0 ] && [ -t 1 ] && tty=--tty; cmd='$(subst ','\'',$(value CMD))'; \
	docker run --rm --interactive $$tty $(DEV_RUN) $(DEV_IMAGE) bash $${cmd:+-c "$$cmd"}

# Writes web/src/api.gen.ts from the Go types in internal/api; a test in make test fails when it is out of date.
types:
	go run ./cmd/gentypes

# Writes PiggyBank's tokens (web/piggybank/src/tokens) from DESIGN.md's frontmatter; make test fails when they are out of date.
tokens:
	go run ./cmd/gentokens

# Writes sdk/ui/components.json, the schema of PiggyBank's components open to plugins, from each <Name>.plugin.ts, and sdk/components.gen.go, its typed builders, and sdk/GUIDE.md's component table; make test fails when any is out of date.
components:
	cd web && node piggybank/scripts/plugin-schema.ts ../sdk/ui/components.json
	cd sdk && go run ./internal/gencomponents ui/components.json components.gen.go GUIDE.md

# Writes the internal/<pkg>/q packages from each queries.sql and the migrations; make lint fails when they are out of date.
sqlc:
	$(SQLC) generate

# Scans the whole git history for secrets.
secrets:
	$(GITLEAKS) git --config .gitleaks.toml --redact --no-banner .

# Installs the gitleaks pre-commit hook. The hooks directory is shared by every worktree, so a different hook is never overwritten.
hooks:
	@hook="$$(git rev-parse --git-path hooks)/pre-commit"; \
	if [ -e "$$hook" ] && ! cmp -s "$$hook" scripts/pre-commit; then echo "hooks: $$hook already exists and differs from scripts/pre-commit; remove or merge it by hand"; exit 1; fi; \
	cp scripts/pre-commit "$$hook" && chmod +x "$$hook" && echo "hooks: installed $$hook"

web/node_modules/.package-lock.json: web/package-lock.json
	cd web && npm ci

# The Go packages embed web/dist, so every Go target needs it built first.
web/dist/index.html: web/node_modules/.package-lock.json $(WEB_SOURCES)
	cd web && npm run build
