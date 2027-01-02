# Donna: agent instructions

Donna turns brain dumps (text, voice and photos) into tasks, calendar events, notes and other actions. It has four components, and every backend change belongs to one of them:

- **Donna Core** is the HTTP API, user decisions, approvals and the execution of approved plans. It runs in the `api` process.
- **Donna Agent** is a language model in a loop. It loads the thread and stores the round, including any plan, questions or `done`. It never executes a tool.
- **Donna Tools** is the MCP servers and the catalogue that marks each tool pure or impure.
- **Donna Memory** is what Donna knows about the user, reached over MCP by the agent and through Core's API by the user.


## Working on a change

Read the relevant code and docs (`DEV.md`, `RELEASING.md`, `deploy/README.md`, `api/openapi.yaml`). Run the checks below.

- Update this file if a convention changes.
- Update `DEV.md`, `RELEASING.md` or `deploy/README.md` when the behaviour they describe changes.
- Do not edit the repository root `README.md` unless the user asks.
- When a change or removal updates docs, comments or other prose, describe the current behaviour. Do not explain what was removed or what is no longer done.
- If a decision is genuinely the user's (cost, product behaviour, anything irreversible), ask before changing it.
- Don't work around a blocker silently.

## Repository layout

`api/`, `agent/`, `memory/` and `mcp-runner/` (Go processes), `shared/` (Go packages used by more than one process, including `store`), `js-mcp/` (sandboxed JavaScript MCP server, TypeScript), `database/` (desired schema and goose migrations), `web/` (TypeScript client), `deploy/`, `scripts/`. Local run instructions are in `DEV.md`.

## Backend conventions

- Go, current stable release; Fiber v3 for HTTP; pgx (`pgxpool`) for Postgres, no ORM; `log/slog` for logging; errors wrapped with `fmt.Errorf("…: %w", err)`.
- **OpenAPI first.** `api/openapi.yaml` is the source of truth for the HTTP API. Schemas live in `api/schemas.yaml` and are referenced from `openapi.yaml`. Run `go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...` at the repository root to regenerate generated API code (config in `api/server.cfg.yaml` and `shared/apitypes`). `shared/apitypes` is generated from `schemas.yaml`; the Fiber server and handlers use those models. Never edit generated files. Handlers are methods on the API server type, one file per area. oapi-codegen embeds the spec; `api.RequiresAuth`, `api.OperationID` and `api.GrantableOperations` read it, and auth middleware uses `api.RequiresAuth`. The HTTP API is served under `/api`. OpenAPI models live in `shared/apitypes`.
- **HTTP errors.** Handlers and auth middleware return `fiber.NewError`. `api.NewApp` installs an `ErrorHandler` that writes the OpenAPI `{"error": "..."}` body. Unexpected errors are logged and returned as a generic 500.
- **Configuration** is `config.yaml` loaded with Viper into the typed struct in `shared/config/`. New static settings get a field, a default, validation and an entry in `config.example.yaml`. External MCP servers are added from Manage and stored in the database. Values the web UI can change live in the database. Secrets come from the environment. Locally, `.env` at the repository root is loaded with godotenv; a variable already set in the environment is left unchanged.
- **Store.** `shared/store` is the only package that runs SQL against Donna tables. Call sites use methods such as `store.ListThreads()`. Where a row matches an HTTP schema, store uses `shared/apitypes`. A store runs on the pool or on a transaction. `Using` binds a store or a domain service to a transaction; write methods join that transaction or start one. Compose several writes by binding each service with `Using` on the same store. `store.WithTx` and `store.InTx` run a function in a transaction and can return its result. River inserts take the store and require it to be in a transaction.

- **Component boundaries** are enforced by `depguard`. The agent loads the thread and stores the round through `store` and the shared thread, question and plan packages, and lists tools through `tools.Reader`. Only Core uses `tools.Executor`. Each process `main.go` wires that process.
- **Tools.** Every agent tool is an MCP tool, used under its server's own name and schema. Core, Agent and the clients contain no code for a particular tool or service. Prefer a service's own MCP server, added from Manage; otherwise add one of Donna's HTTP MCP servers. Manage can browse the mcp.tc catalogue at `registry.url` on `/settings/registry` by category, popularity and search, and add a published remote streamable HTTP or SSE server, or a local npx or uvx server. Home and category pages list servers Donna can add. Search also shows listings Donna cannot add, with a reason. Remote servers are reached with streamable HTTP or SSE. Local stdio servers run in the `mcp-runner` process and are stored and reached as streamable HTTP. The api process asks mcp-runner at `mcp-runner.url` to start a stdio server for probe and save. A tool is impure unless it only reads or computes. Never retry an impure call automatically. When a server pauses a call with a form that offers `ALLOW_ONCE`, Donna answers Allow once and continues that same call. A read that sends private data elsewhere is impure. Catalogue name, note and tool classification for Donna's own servers live in `shared/servers/`; `servers.RegisterOwn` registers them from the api and agent processes. The JavaScript MCP server is TypeScript in `js-mcp/`, reached over streamable HTTP. Memory MCP is the `memory` process, also streamable HTTP. Follow-ups MCP is served by the `api` process at `followups.url`. Catalogue lookup MCP is served by the `api` process at `catalogue.url`. The agent prompt lists each enabled tool by name, access, trust and required argument names. Before each turn Donna ranks those tools against the user's text and includes the description, note and schema for the top matches. The agent calls `catalogue.describe` when it needs a tool's description, optional arguments or full schema for a tool whose schema is not already in the prompt. Memory theme hints from hybrid or full-text search are added to the thread prompt; they do not include memory text, and the agent still decides whether to search. Local and production Compose both run the `donna-js-mcp` image and the `donna-mcp-runner` image. The js-mcp image and `npm test` in `js-mcp/` need Node 24 or later. The mcp-runner image includes Node 24 (`npx`) and `uv` (`uvx`).
- **Robots** use the main HTTP API. A robot token may call only the operation IDs stored on that robot. An account JWT may call every authenticated operation. Threads can be created via the API.
- **Jobs** use River, only through `shared/jobs/`. Enqueue in the same transaction as the write that causes the job. Insert and cancel take the store for that transaction. Agent jobs use the `agent` queue. Approved tool calls use the `execute` queue. While any MCP server is unavailable, those two queues stay paused.
- **Time**: store `timestamptz`, compute in the thread's IANA zone. The captured clock is in the thread.
- **Tests**: standard `testing` package, with `github.com/stretchr/testify` `assert` and `require`. Use `require` when the rest of the test cannot continue; use `assert` otherwise. Prefer a `<package>_test` package so tests exercise exported behaviour. Use a same-package test only when the logic is complex enough that testing it through the exported API would be awkward or incomplete. Remaining same-package tests: `shared/attachments/s3_test.go` covers unexported `seekableBody`, which the AWS SDK needs because `PutObject` rewinds the body; `agent/loop/model_test.go` covers unexported `repairOnce`. Depend on interfaces at the call site. In tests, use an existing dedicated fake (`inference.FakeChat`, `inference.FakeEmbedding`) or a mock generated by mockery (`.mockery.yml`, run with `go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...`). Do not add new hand-rolled stubs, and do not inject behaviour by swapping unexported package variables or other test-only hooks. Tests that need Postgres use the shared helper, never a developer database. Locally the helper starts testcontainers-go with the pgvector image. In CI it uses `TEST_DATABASE_URL` pointing at a throwaway pgvector service. Check pipelines run on pull requests, so they use a Woodpecker service container for Postgres. The `images` check and the tag pipeline image publish step mount the agent Docker socket. CI runs `go test -p 1 . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...` so packages share that server one at a time: pull visibility uses the cluster-wide snapshot xmin. The LLM, embeddings and MCP servers are faked in tests. Attachment tests point `S3Store` at an in-process S3 server from `gofakes3`. Nothing external is called.
- **CI Go cache**: the Woodpecker `backend` step mounts `/var/cache/woodpecker/donna/go-mod` and `/var/cache/woodpecker/donna/go-build` from the agent. That needs trusted volumes. Lint, generate, test and migrations run in that one step so they share the cache. The lint command also checks `gofmt` and `goimports`.
- **CI images**: the Woodpecker `images` step mounts `/var/run/docker.sock`, runs `scripts/check-images.sh`, validates `deploy/docker-compose.yml`, and builds the four release images without pushing.
- **CI checks**: `backend`, `js-mcp`, `scripts` and `web` run in parallel. `images` waits for those four.
- **Lint**: golangci-lint is pinned in `golangci-lint.mod` and `golangci-lint.sum`, separate from the application module, and run with `go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...`. `.golangci.yml` enables `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, `testifylint`, `depguard` and `wsl_v5`, and the `gofmt` and `goimports` formatters, and excludes generated API code and mockery output. Format Go with `go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint fmt . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...` before linting; CI fails if files are not formatted. `depguard` enforces the component boundaries: the agent loop may import only agent, threads, questions, plans, attachments, media, inference, jobs, tools and store; `shared/memory` may import only memory, inference, jobs, store, `shared/servers/memory` and `shared/words`; only process mains may import the agent loop; only process mains, tools wiring, the memory MCP, the follow-ups MCP, the catalogue MCP and `shared/servers` may import `servers`.

## Database

Goose through the `./migrate-local` wrapper, which loads `.env`. The goose CLI is pinned as a Go tool at the repository root.

1. Edit `database/schema.sql` to the desired state. One of Donna's MCP servers that needs tables keeps them in a Postgres schema named after it.
2. Add a new SQL file in `database/migrations/` (`NNNNN_name.sql`) with `-- +goose Up` and `-- +goose Down`. Wrap PL/pgSQL in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
3. `./migrate-local up` (and `./migrate-local status`).

Never edit an applied migration; write a new one. The dev database image must include pgvector. River's tables live in the `river` schema and are managed by `rivermigrate`, not goose.

## Web conventions

- TypeScript 7, Vite and React in `web/`. Routing is TanStack Router with the route table in `web/src/router.tsx`. Server state is TanStack Query. UI components are Flowbite React with a plain serif theme and sharp corners in `web/src/theme.ts` and `web/src/index.css`. Shared helpers such as settings, thread status labels and the scratchpad live in `web/src/lib/`.
- Pages live in `web/src/pages/`. Each page has a directory with `index.tsx` for the page and any page-only components beside it. A component used by more than one page lives in `web/src/components/`. One React component per file.
- Orval generates query hooks from `api/openapi.yaml` into `web/src/api/generated.ts`. Do not edit that file. Long lists use the generated infinite query hooks. Review loads clarifying threads with `status=clarifying` and awaiting-approval threads with `status=awaiting_approval`, and the Review badge uses those lists' `total` values. The axios mutator in `web/src/api/mutator.ts` adds the access JWT and uses the page origin. Vite and the production web container proxy `/api` to the api process.
- The web app talks only to the HTTP API. Render every tool call the same way, from its summary, tool, arguments, status and result.
- oxlint lives in `web/`. There is no automated web test suite. Verify web changes with the Cursor browser tool. Local `make dev` keeps a development account whose password is `donna-local-dev`; log in with that password for logged-in checks. That account is local only and is not used in production. Regenerate the client with `npm run generate` in `web/` (or `make generate`). Commit `web/.flowbite-react/config.json`, `init.tsx` and `.gitignore`. The generated `class-list.json` is ignored; Vite writes it on `dev` and `build`.

## Checks

Run before finishing any change:

- Backend: `go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/... && go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint fmt . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/... && go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/... && go test . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...`
- JavaScript MCP server: `npm ci --prefix js-mcp && npm test --prefix js-mcp` when `js-mcp/` changed
- Scripts: `npm ci --prefix scripts && npm test --prefix scripts` when `scripts/` changed
- Images: `sh scripts/check-images.sh` when `deploy/` changed
- Database: `./migrate-local up` on an empty database, then `./migrate-local status`, when migrations changed
- Web: `cd web && npm ci && npm run lint && npm run build` when web code changed. Verify user-visible web changes with the Cursor browser tool, logging in with the local development account when the screen needs it.

## Open source and private data

The repository is public on GitHub under Apache-2.0; don't add GPL or AGPL dependencies. Never commit personal data or secrets: real names, addresses, host names, domains, IPs, API keys, tokens, real brain dumps or the user's notes. Use invented examples in docs, tests and fixtures. If you spot personal data already committed, tell the user.

## Git and CI

Don't commit or push unless the user asks. CI is Woodpecker (`.woodpecker/`); releases go to GitHub Releases and GHCR (see `RELEASING.md`). Pull requests carry exactly one change-type label: `security`, `feature`, `fix`, `docs`, `test`, `deps` or `chore`.
