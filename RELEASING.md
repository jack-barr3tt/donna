# Releasing

Pull requests and pushes to `main` lint the Go module, check generated files, run the tests, check migrations, run the script tests, validate the production Compose file, and build the `donna`, `donna-web`, `donna-js-mcp` and `donna-mcp-runner` images. Pull requests also need one change-type label.

A pull request has one change-type label: `security`, `feature`, `fix`, `docs`, `test`, `deps`, or `chore`. Create those labels on the repository. The pull request check reads the pull request's current labels from GitHub and fails otherwise, and it reruns when the labels change. Other labels can sit alongside that one.

On `main`, with a clean working tree:

```bash
npm ci --prefix scripts
scripts/tagbump
```

The script lists the merged pull requests since the previous tag, then asks for `patch`, `minor`, or `major`. A note is the pull request title linked to that pull request, under the heading for its label. The tag is lightweight. With no tags yet, the count starts at `v0.0.0`. GitHub API calls use `GITHUB_TOKEN` or `GH_TOKEN` when set, otherwise `gh auth token`.

Push `main` and the tag. The script prints the exact command. Woodpecker opens a GitHub release with those notes, then publishes `ghcr.io/<owner>/donna:<version>`, `ghcr.io/<owner>/donna-web:<version>`, `ghcr.io/<owner>/donna-js-mcp:<version>` and `ghcr.io/<owner>/donna-mcp-runner:<version>` (and `:latest` for each) when `api/`, `agent/`, `memory/`, `mcp-runner/`, `shared/`, `js-mcp/`, `database/`, `deploy/`, `web/`, `go.mod`, `go.sum`, `generate.go`, or `config.example.yaml` changed since the previous tag. The first tag publishes the images. `:latest` stays on the last images that were published. After the GitHub release, Woodpecker deploys those images to the host. Host setup is in [`deploy/README.md`](deploy/README.md).

Tag pipelines need `registry_user`, `registry_token`, `github_token`, `deploy_ssh_key`, `deploy_host`, `deploy_user` and `deploy_path`.

## Local script tests

```bash
npm ci --prefix scripts
npm test --prefix scripts
```
