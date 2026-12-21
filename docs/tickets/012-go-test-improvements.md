# 012: Go test improvements

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 011
- **Spec:** none; conventions live in `AGENTS.md`

## Goal

Bring the existing Go tests onto one set of conventions, and record those conventions in `AGENTS.md` so later tickets follow them: external `<package>_test` packages by default, testify `assert` and `require`, dedicated fakes or a mocking library instead of hand-rolled stubs, and a first look at coverage without a gate.

## Scope

- Update the **Tests** bullet in `AGENTS.md`:
  - Prefer a `<package>_test` package so tests exercise exported behaviour.
  - Use a same-package test only when the logic is complex enough that testing it through the exported API would be awkward or incomplete. Record each remaining same-package test and why in Notes.
  - Use `github.com/stretchr/testify` `assert` and `require` for assertions. `require` when the rest of the test cannot continue; `assert` otherwise.
  - Depend on interfaces at the call site. In tests, use an existing dedicated fake (for example `inference.FakeChat` and `inference.FakeEmbedding`) or a mock from a chosen library. Do not add new hand-rolled stubs, and do not inject behaviour by swapping unexported package variables or other test-only hooks.
  - Keep the existing rules: shared Postgres helper, fakes for the LLM, embeddings, integrations and blob store, nothing external called.
- Choose a mocking library that is compatible with Apache-2.0 (no GPL or AGPL). Prefer generated mocks from interfaces the production code already uses. If a dedicated fake already exists and is enough, keep it.
- Refactor every existing `backend/**/*_test.go` file to follow the conventions above, including moving same-package tests to `<package>_test` where that is practical.
- Add testify as a direct module dependency. Enable `testifylint` in `backend/.golangci.yml` if it works with the pinned golangci-lint.
- Investigate coverage: run `go test` with coverage locally, note the current numbers and any packages that look thin, and say whether CI should publish a coverage report later. Do not add a coverage threshold, fail the build on coverage, or block merges on it.
- If CI should collect coverage as a non-gating artefact or log line, add that; otherwise leave CI as it is and record the recommendation in Notes.

## Out of scope

Web tests, iOS tests, evals, and any coverage standard or merge gate. New product behaviour.

## Acceptance criteria

- [ ] `AGENTS.md` states the `<package>_test`, testify, and fake/mock conventions above.
- [ ] Existing Go tests use testify `assert`/`require`, and same-package tests remain only where Notes justify them.
- [ ] Hand-rolled test stubs are replaced with dedicated fakes or generated/library mocks, except where Notes justify keeping one.
- [ ] `cd backend && go generate ./... && go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./... && go test ./...` passes.
- [ ] Notes record current coverage, thin spots, and whether to monitor coverage in CI later. No coverage gate is added.

## Notes

- Current same-package tests: `inference`, `config`, `api` (`health_test.go`, `paths_test.go`), `attachments` (`s3_test.go`), `webui`. Other packages already use `<package>_test`.
- `inference.FakeChat` and `inference.FakeEmbedding` are the dedicated fakes later tickets should keep using.
- `github.com/stretchr/testify` is already an indirect dependency. `api/health_test.go` uses a hand-rolled `stubPinger` / `stubProbe`.
