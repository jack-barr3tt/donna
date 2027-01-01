#!/bin/sh
# Validate the production Compose file and build the release images.
# Does not push. Uses dummy host files when deploy/.env is missing.
set -eu

root="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
cd "$root"

created_env=0
if [ ! -f deploy/.env ]; then
	cp deploy/.env.example deploy/.env
	created_env=1
fi

cleanup() {
	if [ "$created_env" -eq 1 ]; then
		rm -f deploy/.env
	fi
}
trap cleanup EXIT

docker compose -f deploy/docker-compose.yml config >/dev/null

docker build \
	--provenance=false \
	--sbom=false \
	-f deploy/Dockerfile \
	-t donna:ci \
	.
docker build \
	--provenance=false \
	--sbom=false \
	-f deploy/Dockerfile.web \
	-t donna-web:ci \
	.
docker build \
	--provenance=false \
	--sbom=false \
	-f deploy/Dockerfile.js-mcp \
	-t donna-js-mcp:ci \
	.
docker build \
	--provenance=false \
	--sbom=false \
	-f deploy/Dockerfile.mcp-runner \
	-t donna-mcp-runner:ci \
	.
