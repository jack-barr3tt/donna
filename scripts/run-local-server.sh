#!/usr/bin/env bash
# Air entrypoint: run the built backend with the local config file.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
config="$("$root/scripts/local-config.sh")"
cd "$root/backend"
exec ./tmp/main --config "$config"
