# 001: Backend scaffold and configuration

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** none
- **Spec:** §2, §2.3, §4, §7

## Goal

A runnable Go service in `backend/` with typed configuration, OpenAPI code generation and a health endpoint, which every later backend ticket builds on.

## Scope

- Go module in `backend/`, `main.go` starting a Fiber app with graceful shutdown on SIGINT/SIGTERM and `log/slog` JSON logging.
- `backend/config/`: the full `Config` struct from spec §2.3 (all sections, even those later tickets use), loaded with Viper from a path given by `--config` or `DONNA_CONFIG` (default `config.yaml`), `UnmarshalExact`, `DONNA_` environment overrides with `.` mapped to `_`, durations parsed, defaults set in code, and a `Validate()` that checks ranges and required URLs. Secrets are read separately from the environment (`DATABASE_URL`, `ENCRYPTION_KEY`, …) into a `Secrets` struct, never from the file. Locally, `backend/.env` is loaded with godotenv.
- `config.example.yaml` at the repo root matching spec §2.3, and `backend/.env.example`.
- `backend/openapi.yaml` with `GET /health` only, `backend/server.cfg.yaml` (fiber-v3-server and models), `//go:generate` producing `backend/api/gen.go`, and a handler returning `{"status":"ok"}` (later tickets add dependency checks).
- golangci-lint pinned in `backend/golangci-lint.mod` / `backend/golangci-lint.sum` and run with `go run -modfile=golangci-lint.mod`. `backend/.golangci.yml` enables errcheck, govet, ineffassign, staticcheck and unused, and excludes `api/gen.go`.
- Air config for live reload (`backend/.air.toml`).

## Out of scope

Database, auth, jobs (002 and 003).

## Acceptance criteria

- [x] `go generate ./... && go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./... && go test ./...` passes in `backend/`.
- [x] `go run . --config ../config.example.yaml` starts and `GET /health` returns 200.
- [x] Config tests: example file loads; an unknown key fails with a clear error; `DONNA_TRIAGE_MAX_ROUNDS=7` overrides the file; an out-of-range value fails validation; a secret placed in the YAML is not read.
- [x] `config.example.yaml` and the struct agree (a test loads the example with `UnmarshalExact`).

## Notes

- Viper lowercases keys; use `mapstructure` tags everywhere.
- Viper's default `.` key delimiter splits `approval_defaults.task.create` into nested maps. Loading uses `viper.KeyDelimiter("::")` so those keys stay intact. Keep that delimiter when adding keys.
- Fiber v2 is deprecated, so this ticket uses Fiber v3 and `fiber-v3-server`. Handlers take `fiber.Ctx`, not `*fiber.Ctx`. Spec §2, AGENTS.md and this ticket were updated.
- `Secrets` currently reads `DATABASE_URL` and `ENCRYPTION_KEY`. Later tickets add more environment secrets; do not put them in `config.yaml`. Startup loads `backend/.env` with godotenv before reading secrets. A missing `.env` is fine; a variable already in the environment is not overwritten.
- golangci-lint is pinned in `backend/golangci-lint.mod` and `backend/golangci-lint.sum`, kept out of the application `go.mod`. Run it with `go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./...`. The config enables errcheck, govet, ineffassign, staticcheck and unused, and excludes `api/gen.go`.
- `go generate` uses `go tool oapi-codegen`; no separate install is required.
