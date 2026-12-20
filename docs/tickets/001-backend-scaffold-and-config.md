# 001: Backend scaffold and configuration

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** none
- **Spec:** §2, §2.3, §4, §7

## Goal

A runnable Go service in `backend/` with typed configuration, OpenAPI code generation and a health endpoint, which every later backend ticket builds on.

## Scope

- Go module in `backend/`, `main.go` starting a Fiber app with graceful shutdown on SIGINT/SIGTERM and `log/slog` JSON logging.
- `backend/config/`: the full `Config` struct from spec §2.3 (all sections, even those later tickets use), loaded with Viper from a path given by `--config` or `DONNA_CONFIG` (default `config.yaml`), `UnmarshalExact`, `DONNA_` environment overrides with `.` mapped to `_`, durations parsed, defaults set in code, and a `Validate()` that checks ranges and required URLs. Secrets are read separately from the environment (`DATABASE_URL`, `ENCRYPTION_KEY`, …) into a `Secrets` struct, never from the file.
- `config.example.yaml` at the repo root matching spec §2.3, and `backend/.env.example`.
- `backend/openapi.yaml` with `GET /health` only, `backend/server.cfg.yaml` (fiber-server and models), `//go:generate` producing `backend/api/gen.go`, and a handler returning `{"status":"ok"}` (later tickets add dependency checks).
- `.golangci.yml` with a sensible linter set (errcheck, govet, staticcheck, revive, gosec, errorlint) and generated files excluded.
- Air config for live reload (`backend/.air.toml`).

## Out of scope

Database, auth, jobs (002 and 003).

## Acceptance criteria

- [ ] `go generate ./... && golangci-lint run && go test ./...` passes in `backend/`.
- [ ] `go run . --config ../config.example.yaml` starts and `GET /health` returns 200.
- [ ] Config tests: example file loads; an unknown key fails with a clear error; `DONNA_TRIAGE_MAX_ROUNDS=7` overrides the file; an out-of-range value fails validation; a secret placed in the YAML is not read.
- [ ] `config.example.yaml` and the struct agree (a test loads the example with `UnmarshalExact`).

## Notes

- Viper lowercases keys; use `mapstructure` tags everywhere.
