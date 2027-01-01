#!/bin/sh
# Run on the host from the deploy directory (the directory that holds
# docker-compose.yml). Pulls the donna, js-mcp and mcp-runner images, applies migrations
# with the new donna image while the old containers keep running, then
# recreates the stack.
set -eu

root="$(CDPATH= cd -- "$(dirname "$0")" && pwd)"
if [ -f "$root/docker-compose.yml" ]; then
	deploy_dir="$root"
elif [ -f "$root/../deploy/docker-compose.yml" ]; then
	deploy_dir="$(CDPATH= cd -- "$root/../deploy" && pwd)"
else
	echo "docker-compose.yml not found next to deploy.sh or in ../deploy" >&2
	exit 1
fi

cd "$deploy_dir"

caller_registry="${REGISTRY-}"
caller_tag="${IMAGE_TAG-}"
caller_version="${VERSION-}"

if [ -f .env ]; then
	set -a
	# shellcheck disable=SC1091
	. ./.env
	set +a
fi

if [ -n "$caller_registry" ]; then
	REGISTRY="$caller_registry"
fi
if [ -n "$caller_tag" ]; then
	IMAGE_TAG="$caller_tag"
fi
if [ -n "$caller_version" ]; then
	VERSION="$caller_version"
fi

REGISTRY="${REGISTRY:-ghcr.io/jack-barr3tt}"
IMAGE_TAG="${IMAGE_TAG:-latest}"
if [ -n "${VERSION:-}" ]; then
	IMAGE_TAG="$VERSION"
fi
export REGISTRY IMAGE_TAG

if [ -n "${VERSION:-}" ] && [ -f .env ]; then
	if grep -q '^IMAGE_TAG=' .env; then
		tmp="$(mktemp "${deploy_dir}/.env.XXXXXX")"
		cp -p .env "$tmp"
		sed "s/^IMAGE_TAG=.*/IMAGE_TAG=${IMAGE_TAG}/" .env > "$tmp"
		mv "$tmp" .env
	else
		printf '\nIMAGE_TAG=%s\n' "$IMAGE_TAG" >> .env
	fi
fi

compose() {
	docker compose -f docker-compose.yml "$@"
}

compose pull donna-web donna-api donna-agent donna-memory donna-mcp-runner js-mcp rustfs postgres

# Postgres and RustFS must be up before migrations. The previous containers
# stay up until migrations succeed.
compose up -d --wait postgres rustfs

# Migrate with the new donna image before replacing the running containers.
# A failed migration exits here and leaves the old stack up.
compose run --rm --no-deps -e DONNA_MIGRATE_ONLY=1 donna-api

compose up -d --remove-orphans
