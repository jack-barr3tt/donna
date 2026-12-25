#!/usr/bin/env bash
# Air entrypoint: run a built Donna process with the local config file.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
process="${1:?process name is required}"
config="$("$root/scripts/local-config.sh")"
cd "$root"
exec "./${process}/tmp/${process}" --config "$config"
