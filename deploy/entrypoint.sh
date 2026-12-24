#!/bin/sh
# Start one Donna process from the shared image: api, agent or memory.
# The api process applies pending goose migrations first.
# DONNA_MIGRATE_ONLY=1 applies migrations and exits, so a deploy can migrate
# with the new image while the previous containers are still running.
set -eu

role="${1:-api}"
case "$role" in
api|agent|memory) ;;
*)
	echo "usage: entrypoint.sh api|agent|memory" >&2
	exit 1
	;;
esac

if [ -z "${DATABASE_URL:-}" ] && [ -f /app/.env ]; then
	# Load DATABASE_URL and the other secrets when Compose did not inject them.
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

case "$role" in
api)
	migrations_dir="${DONNA_MIGRATIONS_DIR:-/app/database/migrations}"
	goose -dir "$migrations_dir" postgres "$DATABASE_URL" up

	if [ "${DONNA_MIGRATE_ONLY:-}" = "1" ]; then
		exit 0
	fi

	exec /usr/local/bin/donna-api --config "$config"
	;;
agent)
	exec /usr/local/bin/donna-agent --config "$config"
	;;
memory)
	exec /usr/local/bin/donna-memory --config "$config"
	;;
*)
	echo "usage: entrypoint.sh api|agent|memory" >&2
	exit 1
	;;
esac
