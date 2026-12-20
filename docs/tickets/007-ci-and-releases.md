# 007: CI and releases

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 002
- **Spec:** §2 (hosting, CI and releases), §2.4

## Goal

Woodpecker CI pipelines for pull requests, `main` and tags on the public GitHub repository, publishing images to GHCR and notes to GitHub Releases.

## Scope

- `.woodpecker/` pipelines:
  - **Pull requests and `main`**: `go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./...` from `backend/`; `go test ./...` (testcontainers needs Docker in the agent; if the agent can't provide it, use a pgvector service container and make `testdb` accept `TEST_DATABASE_URL`, and update AGENTS.md); `go generate` drift check (fail if generated files change); goose migration check: apply migrations at the base revision to a throwaway database, then the head, failing if a new migration's version is not greater than the base's latest; `node --test scripts/`.
  - **Label check**: exactly one change-type label (`security`, `feature`, `fix`, `docs`, `test`, `deps`, `chore`) from `CI_COMMIT_PULL_REQUEST_LABELS`; rerun when labels change (Woodpecker's pull request metadata event; verify it exists in the Woodpecker version in use, and if not, document a workaround).
  - **Tag**: run the checks, build the image and push `ghcr.io/<owner>/donna:<version>` and `:latest` when app, image or deploy files changed since the previous tag; create a GitHub Release with notes from merged PRs grouped by label; then deploy (completed in 010).
- Secrets (`ghcr` token, deploy SSH key and host details) restricted to tag events on the main repository; fork PRs get no secrets and need approval. Document repository and Woodpecker settings in `RELEASING.md`.
- `scripts/tagbump`: lists PRs merged since the previous tag via `gh`, asks for patch, minor or major, creates a lightweight tag, prints the push command. Starts at `v0.0.0`. Release-note and label scripts with Node tests.
- Web: once `web/` exists (008), lint, test and build it on pull requests and `main`. If 008 is not done yet, leave a note on 008 to add the pipeline.
- iOS: once `ios/` exists (011), if a macOS Woodpecker agent (local backend) is available, a pipeline running `xcodegen` and `xcodebuild test` on iOS changes; otherwise document that iOS tests run locally, in RELEASING.md and AGENTS.md.

## Out of scope

Dockerfile and deploy target details (010).

## Acceptance criteria

- [ ] A PR without exactly one change-type label fails the label check.
- [ ] A PR changing `openapi.yaml` without regenerating fails.
- [ ] A migration dated before the base's latest migration fails the migration check.
- [ ] Fork PR pipelines cannot read secrets (verified in Woodpecker settings and recorded in Notes).
- [ ] Script tests pass.

## Notes

- Needs the user to activate the repository in their Woodpecker instance and add secrets; list those steps.
