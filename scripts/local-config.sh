#!/usr/bin/env bash
# Print the config file Air and the local processes should load.
# DONNA_CONFIG wins; otherwise a local config.yaml; otherwise config.example.yaml.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"

if [[ -n "${DONNA_CONFIG:-}" ]]; then
  if [[ "$DONNA_CONFIG" == /* ]]; then
    printf '%s\n' "$DONNA_CONFIG"
  elif [[ -f "$DONNA_CONFIG" ]]; then
    printf '%s\n' "$(cd "$(dirname "$DONNA_CONFIG")" && pwd)/$(basename "$DONNA_CONFIG")"
  elif [[ -f "$root/$DONNA_CONFIG" ]]; then
    printf '%s\n' "$root/$DONNA_CONFIG"
  else
    echo "DONNA_CONFIG=$DONNA_CONFIG not found" >&2
    exit 1
  fi
  exit 0
fi

if [[ -f "$root/config.yaml" ]]; then
  printf '%s\n' "$root/config.yaml"
else
  printf '%s\n' "$root/config.example.yaml"
fi
