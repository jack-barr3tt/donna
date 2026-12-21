# 012: Go test improvements

- **Phase:** 2, Triage v1
- **Status:** done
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

- [x] `AGENTS.md` states the `<package>_test`, testify, and fake/mock conventions above.
- [x] Existing Go tests use testify `assert`/`require`, and same-package tests remain only where Notes justify them.
- [x] Hand-rolled test stubs are replaced with dedicated fakes or generated/library mocks, except where Notes justify keeping one.
- [x] `cd backend && go generate ./... && go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./... && go test ./...` passes.
- [x] Notes record current coverage, thin spots, and whether to monitor coverage in CI later. No coverage gate is added.

## Notes

- Remaining same-package test: `backend/attachments/s3_test.go`. It covers unexported `seekableBody`, which the AWS SDK needs because `PutObject` rewinds the body. Exercising that helper through `S3Store.Put` would require a live S3-compatible server, which tests must not call.
- Mocking library: mockery v3 (`github.com/vektra/mockery/v3`, BSD-3-Clause), pinned as a Go tool. Config is `backend/.mockery.yml`. `go generate ./...` regenerates mocks. `scripts/check-generate.sh` now fails if `backend/api/mocks` drifts. Add a new interface to `.mockery.yml` when a later ticket needs a mock and no dedicated fake exists.
- `api.Pinger` and `api.Availability` are exported so health tests and mockery can use them. Health tests use the generated `mocks.Pinger`, plus `inference.FakeChat` and `inference.FakeEmbedding`. Keep using `inference.FakeChat`, `inference.FakeEmbedding` and `attachments.MemoryStore`.
- `testifylint` is enabled. HTTP test handlers still use `t.Errorf`, because `require` must not run on the handler goroutine.
- Coverage from `go test -coverprofile` on 21 Dec 2026: 51.8% of statements overall, 54.7% excluding `api/gen.go` and mockery output. By package: `config` 73.5%, `inference` 73.0%, `db` 71.7%, `sync` 62.6%, `api` 53.4%, `attachments` 50.7%, `captures` 50.0%, `jobs` 50.0%, `auth` 48.1%, `webui` 46.2%. `main`, `internal/testdb` and `api/mocks` have no tests of their own.
- Thin spots: `main` and the API-key CLI; `attachments` S3 client (`NewS3Store` and the store methods are 0%, by design while tests use `MemoryStore`); attachment retention worker; capture `List`, `Retry` and transcript helpers; `api.RetryCapture` and `api.RegisterDevice`; `auth.SetAPNsToken`; `webui.FindDist` fallback paths. `inference.FakeChat` shows 0% in the inference package because later packages use it and default coverage is per package under test.
- CI recommendation: leave CI unchanged for now. After the triage pipeline lands, print non-gating package coverage in the backend step, excluding generated files. Do not add a threshold or publish a merge-gating report.
