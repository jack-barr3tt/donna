#!/bin/sh
# Apply pending goose migrations, then start Donna.
# DONNA_MIGRATE_ONLY=1 applies migrations and exits, so a deploy can migrate
# with the new image while the previous container is still running.
set -eu

if [ -z "${DATABASE_URL:-}" ] && [ -f /app/backend/.env ]; then
	# Load DATABASE_URL and the other secrets when Compose did not inject them.
	set -a
	# shellcheck disable=SC1091
	. /app/backend/.env
	set +a
fi

if [ -z "${DATABASE_URL:-}" ]; then
	echo "DATABASE_URL is required" >&2
	exit 1
fi

migrations_dir="${DONNA_MIGRATIONS_DIR:-/app/database/migrations}"
goose -dir "$migrations_dir" postgres "$DATABASE_URL" up

if [ "${DONNA_MIGRATE_ONLY:-}" = "1" ]; then
	exit 0
fi

config="${DONNA_CONFIG:-/config/config.yaml}"
exec /usr/local/bin/donna --config "$config"
