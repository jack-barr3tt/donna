#!/bin/sh
# Tag pipeline: copy the compose files to the host and restart Donna.
# Host, user, path and the SSH key come from Woodpecker secrets.
set -eu

if [ -z "${DEPLOY_SSH_KEY:-}" ] || [ -z "${DEPLOY_HOST:-}" ] || [ -z "${DEPLOY_USER:-}" ] || [ -z "${DEPLOY_PATH:-}" ]; then
	echo "deploy_ssh_key, deploy_host, deploy_user and deploy_path secrets are required" >&2
	exit 1
fi

version="${VERSION:-${CI_COMMIT_TAG:-}}"
version="${version#v}"
if ! echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
	echo "VERSION must be a semver tag, got '$version'" >&2
	exit 1
fi

owner="${CI_REPO_OWNER:-}"
if [ -z "$owner" ]; then
	echo "CI_REPO_OWNER is required" >&2
	exit 1
fi

if [ -f .release/publish ] && ! grep -qx image .release/publish; then
	echo "image unchanged since the previous tag; skipping deploy"
	exit 0
fi

root="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
key_file="$(mktemp)"
trap 'rm -f "$key_file"' EXIT
printf '%s\n' "$DEPLOY_SSH_KEY" > "$key_file"
chmod 600 "$key_file"

ssh_opts="-i $key_file -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"
remote="${DEPLOY_USER}@${DEPLOY_HOST}"
# shellcheck disable=SC2086
ssh $ssh_opts "$remote" "mkdir -p '$DEPLOY_PATH'"
# shellcheck disable=SC2086
scp $ssh_opts \
	"$root/deploy/docker-compose.yml" \
	"$root/deploy/.env.example" \
	"$root/scripts/deploy.sh" \
	"$remote:$DEPLOY_PATH/"
# shellcheck disable=SC2086
ssh $ssh_opts "$remote" "chmod 755 '$DEPLOY_PATH/deploy.sh' && cd '$DEPLOY_PATH' && REGISTRY='ghcr.io/${owner}' IMAGE_TAG='$version' VERSION='$version' ./deploy.sh"
