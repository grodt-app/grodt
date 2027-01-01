# The Grodt image: the core binary, with the web app embedded, on a minimal non-root base. Build it with
# `make image`. The build stages run on the builder's own platform and Go cross-compiles, so building for another
# platform needs no emulation: the last stage only copies.

FROM --platform=$BUILDPLATFORM node:26.15.1-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
COPY web/piggybank/package.json piggybank/
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS core
WORKDIR /src
COPY go.mod go.sum ./
COPY sdk/go.mod sdk/go.sum sdk/
RUN go mod download
COPY . .
COPY --from=web /src/web/dist web/dist
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/grodt ./cmd/grodt \
    && mkdir -p /out/data/plugins /out/data/backups

# static-debian13, nonroot: no shell, no package manager, user 65532.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
# The source label links the ghcr package to the repository; the version is the tag or commit the image was built from.
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/grodt-app/grodt" \
      org.opencontainers.image.description="Grodt, a self-hosted portfolio tracker" \
      org.opencontainers.image.version="$VERSION"
COPY --from=core /out/grodt /usr/local/bin/grodt
# The data folder: the database, the plugin cache and the local backups, owned by the image's user. A
# named volume keeps it, so everything outlives the container.
COPY --from=core --chown=nonroot:nonroot /out/data /data
# The binary's own default HOST stays 127.0.0.1; only in a container must it listen on every address.
ENV HOST=0.0.0.0 PORT=8080 DATA_DIR=/data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=6s --start-period=30s --start-interval=1s CMD ["grodt", "health"]
ENTRYPOINT ["grodt"]
CMD ["serve"]
