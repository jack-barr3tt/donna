# 007: CI and releases

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 002
- **Spec:** §2 (hosting, CI and releases), §2.4

## Goal

Woodpecker CI pipelines for pull requests, `main` and tags on the public GitHub repository, publishing images to GHCR and notes to GitHub Releases.

## Scope

- `.woodpecker/` pipelines:
  - **Pull requests and `main`**: `go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./...` from `backend/`; `go test -p 1 ./...` (testcontainers needs Docker in the agent; if the agent can't provide it, use a pgvector service container and make `testdb` accept `TEST_DATABASE_URL`, and update AGENTS.md; `-p 1` because pull visibility uses the cluster-wide snapshot xmin); `go generate` drift check (fail if generated files change); goose migration check: apply migrations at the base revision to a throwaway database, then the head, failing if a new migration's version is not greater than the base's latest; `npm ci --prefix scripts && npm test --prefix scripts`.
  - **Label check**: exactly one change-type label (`security`, `feature`, `fix`, `docs`, `test`, `deps`, `chore`) from `CI_COMMIT_PULL_REQUEST_LABELS`; rerun when labels change (Woodpecker's pull request metadata event; verify it exists in the Woodpecker version in use, and if not, document a workaround).
  - **Tag**: run the checks, build the image and push `ghcr.io/<owner>/donna:<version>` and `:latest` when app, image or deploy files changed since the previous tag; create a GitHub Release with notes from merged PRs grouped by label; then deploy (completed in 010).
- Secrets (`ghcr` token, deploy SSH key and host details) restricted to tag events on the main repository; fork PRs get no secrets and need approval. `RELEASING.md` describes tags and `scripts/tagbump`.
- `scripts/tagbump`: lists PRs merged since the previous tag, asks for patch, minor or major, creates a lightweight tag, prints the push command. Starts at `v0.0.0`. Release-note and label scripts with Node tests. GitHub API calls use Octokit from `scripts/package.json`.
- Web: once `web/` exists (008), lint and build it on pull requests and `main`. If 008 is not done yet, leave a note on 008 to add the pipeline.
- iOS: once `ios/` exists (041), if a macOS Woodpecker agent (local backend) is available, a pipeline running `xcodegen` and `xcodebuild test` on iOS changes; otherwise document that iOS tests run locally, in RELEASING.md and AGENTS.md.

## Out of scope

Dockerfile and deploy target details (010).

## Acceptance criteria

- [x] A PR without exactly one change-type label fails the label check.
- [x] A PR changing `openapi.yaml` without regenerating fails.
- [x] A migration dated before the base's latest migration fails the migration check.
- [x] Fork PR pipelines cannot read secrets (verified in Woodpecker settings and recorded in Notes).
- [x] Script tests pass.

## Notes

- Woodpecker 3.21 has `pull_request_metadata`. `CI_COMMIT_PULL_REQUEST_LABELS` is a comma-separated list. Enable that repository hook so label changes rerun `.woodpecker/labels.yaml`. The label check loads the pull request's current labels from GitHub. Pull request pipelines have no `github_token`; the public repository API is enough. Woodpecker keeps the labels from the webhook that started a pipeline, and a rerun keeps that snapshot.
- Check pipelines use a `pgvector/pgvector:pg17` service and `TEST_DATABASE_URL`. They run on pull requests, so they use a Woodpecker service container for Postgres. Local `go test ./...` still uses testcontainers.
- Lint, generate, test and migrations run in one `backend` step so they share a Go cache. The step mounts `/var/cache/woodpecker/donna/go-mod` and `/var/cache/woodpecker/donna/go-build` on the agent. Ticket 031 added a `js-mcp` step on `node:24-bookworm` that runs `npm test` in `js-mcp/`.
- `release-changes` runs `npm ci --prefix scripts` before `scripts/release-publish.mjs`, matching `github-release`. The tag step writes `.release/publish` directly so a script failure fails the pipeline. `v0.0.2` skipped the image because that script crashed on a missing `octokit` install and the pipe to `tee` hid the exit code.
- Image publish mounts the agent Docker socket, matching the other Woodpecker release pipelines on this instance. That needs trusted volumes. Keep fork approval required.
- Image publish builds with `--provenance=false` and `--sbom=false`. Docker's default attestation manifests make GHCR deny the first push of `ghcr.io/<owner>/donna`.
- Release scripts, secret names (`registry_user`, `registry_token`, `github_token`) and `tagbump` follow the same pattern as the existing Woodpecker release setup used for other repositories on this instance. GitHub API calls use Octokit. Locally, `tagbump` reads `GITHUB_TOKEN` or `GH_TOKEN`, then `gh auth token`. Merged pull requests since the previous tag come from the closed-pulls list, matched by merge commit.
- Image publish skips until ticket 010 adds `deploy/Dockerfile`. Deploy skips until 010 adds `scripts/ci-deploy.sh`.
- Woodpecker is active for this repository. `registry_user`, `registry_token` and `github_token` are limited to the `tag` event. Require approval is `forks`. Trusted volumes are on. Deploy secrets wait for ticket 010. Pipelines have not run yet because `.woodpecker/` is not on `main`. One-time Woodpecker setup steps are omitted from `RELEASING.md`.
