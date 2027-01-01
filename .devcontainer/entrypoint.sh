#!/bin/sh
# The dev container starts as root only to prepare two things for its user, dev, and then runs its command as dev:
# - dev joins the group of the Docker socket, whose gid is the Docker host's: 0 under OrbStack, docker's on Linux;
# - dev gets the named volume over web/node_modules, which Docker creates owned by root. GRODT_CHECKOUT names the
#   checkout; only a folder owned by root is changed, and only the folder itself.
set -eu

if [ -S /var/run/docker.sock ]; then
	gid=$(stat -c %g /var/run/docker.sock)
	group=$(getent group "$gid" | cut -d: -f1)
	if [ -z "$group" ]; then
		group=docker-host
		groupadd --gid "$gid" "$group"
	fi
	usermod --append --groups "$group" dev
fi

modules="${GRODT_CHECKOUT:-}/web/node_modules"
if [ -n "${GRODT_CHECKOUT:-}" ] && [ -d "$modules" ] && [ "$(stat -c %u "$modules")" = 0 ]; then
	chown dev: "$modules"
fi

export HOME=/home/dev USER=dev LOGNAME=dev
exec setpriv --reuid="$(id -u dev)" --regid="$(id -g dev)" --init-groups -- "$@"
