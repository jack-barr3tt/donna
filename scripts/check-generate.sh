#!/usr/bin/env bash
# Fail if go generate changes committed generated files.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root/backend"
go generate ./...
cd "$root"
if ! git diff --exit-code -- backend/api/gen.go backend/robotapi/gen.go backend/api/mocks; then
  echo "generated files are out of date; run go generate ./... in backend/ and commit the result" >&2
  exit 1
fi
