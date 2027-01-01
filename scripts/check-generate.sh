#!/usr/bin/env bash
# Fail if go generate changes committed generated files.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...
if ! git diff --exit-code -- api/server/gen.go shared/apitypes/types.go api/server/mocks shared/tools/mocks; then
  echo "generated files are out of date; run go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/... at the repository root and commit the result" >&2
  exit 1
fi
