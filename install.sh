#!/bin/sh
# Grodt's install script: run as
# `docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh`. Run it again to update, or update from Settings → Version.
set -eu

# The defaults, each overridden by the variable named beside it (docs/running.md, "Every setting").
DEFAULT_IMAGE=ghcr.io/grodt-app/grodt # GRODT_IMAGE
DEFAULT_VERSION=@TAG@ # GRODT_VERSION; grodt install writes its own version here
DEFAULT_NAME=grodt # GRODT_NAME: the container's name, and its volume's
DEFAULT_DIR=${HOME:-}/.grodt # GRODT_DIR: the folder of grodt.env
DEFAULT_PORT=47638 # GRODT_PORT: the host port, on every interface
DEFAULT_UPDATER=on # GRODT_UPDATER: off leaves the updater out

# The image's own: the port Grodt listens on inside the container (PORT) and its data folder (DATA_DIR).
CONTAINER_PORT=8080
DATA_DIR=/data
# Seconds docker stop waits for Grodt to shut down, and seconds to wait until it is healthy.
STOP_TIMEOUT=30
HEALTH_TIMEOUT=60
# An outside address: the source address of the route to it is this machine's network address.
ROUTE_PROBE=1.1.1.1

# This machine's address on its network: the source address of its default route, else the first of hostname -I, else
# en0's on macOS; empty when none is found.
network_address() {
	address=$(ip -4 route get "$ROUTE_PROBE" 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n 1) || address=
	[ -n "$address" ] || address=$(hostname -I 2>/dev/null | awk '{ print $1 }') || address=
	[ -n "$address" ] || address=$(ipconfig getifaddr en0 2>/dev/null) || address=
	printf '%s' "$address"
}

# run runs a command quietly, keeping what it printed in $output for fail; with --verbose, it prints it instead.
run() {
	output=
	if [ -n "$verbose" ]; then
		"$@" </dev/null >&2
	else
		output=$("$@" </dev/null 2>&1)
	fi
}

# fail prints what failed, then what the last command run printed, such as Docker's own message, and stops.
fail() {
	printf '%s\n' "$1" >&2
	[ -z "$output" ] || printf '%s\n' "$output" >&2
	exit 1
}

main() {
	verbose=
	for arg in "$@"; do
		case "$arg" in
		-v|--verbose) verbose=yes ;;
		*)
			echo "usage: docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh -s -- [--verbose]" >&2
			exit 2
			;;
		esac
	done

	image="${GRODT_IMAGE:-$DEFAULT_IMAGE}:${GRODT_VERSION:-$DEFAULT_VERSION}"
	name="${GRODT_NAME:-$DEFAULT_NAME}"
	envfile="${GRODT_DIR:-$DEFAULT_DIR}/grodt.env"

	updater=${GRODT_UPDATER:-}
	if [ -z "$updater" ] && [ -e "$envfile" ]; then
		updater=$(sed -n 's/^GRODT_UPDATER=//p' "$envfile" | tail -n 1) || updater=
		case "$updater" in
		\"*\") updater=${updater#\"}; updater=${updater%\"} ;;
		\'*\') updater=${updater#\'}; updater=${updater%\'} ;;
		esac
	fi
	case "$updater" in
	off) updater=off ;;
	*) updater=on ;;
	esac

	echo "Pulling $image..."
	if ! run docker pull "$image"; then
		if docker image inspect "$image" </dev/null >/dev/null 2>&1; then
			echo "Could not pull $image; using the copy on this machine." >&2
		else
			fail "Could not pull $image."
		fi
	fi

	publish=
	if [ -n "${GRODT_PORT:-}" ]; then
		publish=$GRODT_PORT
	else
		# The container's configured publish, not docker port's, which is empty while it is stopped or restarting.
		found=$(docker container inspect \
			-f '{{range index .HostConfig.PortBindings "'"$CONTAINER_PORT"'/tcp"}}{{.HostIp}}:{{.HostPort}}{{"\n"}}{{end}}' \
			"$name" </dev/null 2>/dev/null | head -n 1) || found=
		case "$found" in
		:::*|0.0.0.0:*|:[0-9]*) publish=${found##*:} ;;
		*:*:*) publish="[${found%:*}]:${found##*:}" ;;
		*:?*) publish=$found ;;
		esac
		[ -n "$publish" ] || publish=$DEFAULT_PORT
	fi

	echo "Setting up the container $name..."
	# A container, not any object of that name: its volume has the same name, and outlives it.
	if docker container inspect "$name" </dev/null >/dev/null 2>&1; then
		run docker stop -t "$STOP_TIMEOUT" "$name" || fail "Could not stop the container $name."
		run docker rm "$name" || fail "Could not remove the container $name."
	fi
	set -- -d --name "$name" --restart unless-stopped --read-only --tmpfs /tmp \
		-p "$publish:$CONTAINER_PORT" -v "$name:$DATA_DIR"
	[ "$updater" != on ] || set -- "$@" -v "$name-updater:/updater"
	[ ! -e "$envfile" ] || set -- "$@" --env-file "$envfile"
	run docker run "$@" "$image" || fail "Could not start Grodt in the container $name."

	echo "Waiting for Grodt to start..."
	tries=0
	while ! docker exec "$name" grodt health </dev/null >/dev/null 2>&1; do
		tries=$((tries + 1))
		if [ "$tries" -ge "$HEALTH_TIMEOUT" ]; then
			echo "Grodt did not become healthy within $HEALTH_TIMEOUT seconds: see docker logs $name." >&2
			exit 1
		fi
		sleep 1
	done

	run docker rm -f "$name-updater" || true
	if [ "$updater" = on ]; then
		echo "Starting the updater..."
		set -- -d --name "$name-updater" --restart unless-stopped --read-only --no-healthcheck --user 0:0 \
			-v /var/run/docker.sock:/var/run/docker.sock -v "$name-updater:/updater"
		docker_config="${HOME:-}/.docker/config.json"
		[ ! -e "$docker_config" ] || set -- "$@" -v "$docker_config:/docker-config/config.json:ro"
		if ! run docker run "$@" -e GRODT_NAME="$name" "$image" updater; then
			printf '%s\n' "Could not start the updater: Grodt runs, but update it by running this line again." >&2
			[ -z "$output" ] || printf '%s\n' "$output" >&2
		fi
	fi

	# Published on every interface, Grodt answers on this machine's loopback and on its network address, and both are
	# printed; published on one address, only that one.
	port=${publish##*:}
	here= there= loopback=
	case "$publish" in
	*:*) host=${publish%:*} ;;
	*) host= ;;
	esac
	case "$host" in
	''|0.0.0.0|\[::\])
		here=127.0.0.1:$port
		there=$(network_address)
		[ -z "$there" ] || there=$there:$port
		;;
	127.*|localhost|\[::1\])
		here=$publish
		loopback=yes
		;;
	*) here=$publish ;;
	esac

	output=
	code=$(docker exec "$name" grodt setup-code </dev/null 2>/dev/null) ||
		fail "Could not read the setup code: see docker logs $name."
	path=
	[ -z "$code" ] || path="/setup#$code"
	printf 'Grodt is running in the container %s, with its data in the volume %s.\n' "$name" "$name"
	if [ -n "$there" ]; then
		printf 'Open http://%s%s on this machine, or http://%s%s from another machine on the network' "$here" "$path" "$there" "$path"
		[ -z "$code" ] || printf ','
	else
		printf 'Open http://%s%s' "$here" "$path"
	fi
	if [ -n "$code" ]; then
		printf ' to create the first user.\n'
	else
		printf '.\n'
	fi
	if [ -n "$loopback" ]; then
		printf 'Grodt is published on this machine only; run this again with GRODT_PORT=%s to reach it from the network.\n' "$port"
	fi
	if [ ! -e "$envfile" ]; then
		printf 'Settings such as ORIGINS go in %s; run this again after changing it.\n' "$envfile"
	fi
	if [ "$updater" = on ]; then
		printf 'The updater runs in the container %s-updater: update Grodt from Settings → Version.\n' "$name"
	else
		printf 'The updater is off (GRODT_UPDATER=off): update Grodt by running this line again.\n'
	fi
}

main "$@"
