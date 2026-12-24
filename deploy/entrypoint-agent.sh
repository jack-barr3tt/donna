#!/bin/sh
# Start the agent process.
set -eu

if [ -z "${DATABASE_URL:-}" ] && [ -f /app/.env ]; then
	set -a
	# shellcheck disable=SC1091
	. /app/.env
	set +a
fi

if [ -z "${DATABASE_URL:-}" ]; then
	echo "DATABASE_URL is required" >&2
	exit 1
fi

config="${DONNA_CONFIG:-/config/config.yaml}"
exec /usr/local/bin/donna-agent --config "$config"
