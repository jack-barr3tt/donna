# Donna: agent instructions

Donna turns brain dumps (text, voice and photos) into tasks, calendar events, notes and other actions. It has four components (spec §3.2), and every backend change belongs to one of them:

- **Donna Core** is the HTTP API, user decisions, approvals and the execution of approved plans. It runs in the `api` process.
- **Donna Agent** is a language model in a loop. It reads through pure tools, loads the thread and stores the round, including any plan, questions or `done`. It never executes an impure tool.
- **Donna Tools** is the MCP servers and the catalogue that marks each tool pure or impure.
- **Donna Memory** is what Donna knows about the user, reached over MCP by the agent and through Core's API by the user.

Clients (web, then iOS) talk only to Core. The web app is built first and finished before any iOS work; chat and embeddings use OpenAI BYOK until the home GPU server is deployed after the web client, evals and tracing; the iOS app is offline first. The full design is in [`docs/spec.md`](docs/spec.md); read the sections a ticket cites before starting it.

## Working on tickets

Work is split into tickets in [`docs/tickets/`](docs/tickets/README.md), one Markdown file each. The README lists them by phase with their dependencies and status.

1. Pick a ticket whose dependencies are `done`. Read it, the spec sections it cites and the code it builds on.
2. Set its status to `in progress` in the ticket and the README.
3. Implement it. Stay within its scope; if something outside it is needed, add it to the ticket that owns it, or create a new ticket.
4. Check every acceptance criterion, and run the checks below.
5. Set the status to `done`, tick the criteria, and add anything the next agent needs to know under the ticket's `Notes`.

If a ticket is too large to finish well in one session, split it into smaller tickets that each have a testable deliverable, and update the README.

## Keeping the plan current

The spec and tickets are living documents. Throughout every task, look for current or future blockers and needed plan changes: something that turns out harder than planned, a library that doesn't do what the spec assumes, a design that conflicts with another ticket, a missing piece of work, or a change the user asks for in chat.

When you find one:

- Update `docs/spec.md` so it describes what will actually be built. Don't leave the code and the spec disagreeing.
- Update every affected ticket, including future ones (scope, dependencies, acceptance criteria), and the README index. Add, split or remove tickets as needed.
- Update this file if a convention changes.
- When a change or removal updates docs, tickets, comments or other prose, describe the current behaviour. Do not explain what was removed or what is no longer done.
- Tell the user what changed and why in your reply. If the decision is genuinely theirs (cost, product behaviour, anything irreversible), ask before changing the plan.

Don't work around a blocker silently or implement something the spec contradicts.

## Repository layout

See spec §4. In short: `api/`, `agent/` and `memory/` (Go processes), `shared/` (Go packages used by more than one process, including `store`), `js-mcp/` (sandboxed JavaScript MCP server, TypeScript), `database/` (desired schema and goose migrations), `web/` (TypeScript, first client), `ios/` (Swift, after the web app is complete), `deploy/`, `scripts/`, `evals/`, `docs/`. Ticket 004 adds `DEV.md` with local run instructions.

## Backend conventions

- Go, current stable release; Fiber v3 for HTTP; pgx (`pgxpool`) for Postgres, no ORM; `log/slog` for logging; errors wrapped with `fmt.Errorf("…: %w", err)`.
- **OpenAPI first.** `api/openapi.yaml` is the source of truth for the HTTP API. Schemas live in `api/schemas.yaml` and are referenced from `openapi.yaml`. Run `go generate ./...` at the repository root to regenerate generated API code (config in `api/server.cfg.yaml` and `shared/apitypes`). `shared/apitypes` is generated from `schemas.yaml`; the Fiber server and handlers use those models. Never edit generated files. Handlers are methods on the API server type, one file per area. oapi-codegen embeds the spec; `api.RequiresAuth`, `api.OperationID` and `api.GrantableOperations` read it, and auth middleware uses `api.RequiresAuth`. The HTTP API is served under `/api`. OpenAPI models live in `shared/apitypes`.
- **HTTP errors.** Handlers and auth middleware return `fiber.NewError`. `api.NewApp` installs an `ErrorHandler` that writes the OpenAPI `{"error": "..."}` body. Unexpected errors are logged and returned as a generic 500.
- **Configuration** is `config.yaml` loaded with Viper into the typed struct in `shared/config/` (spec §2.3). New static settings get a field, a default, validation and an entry in `config.example.yaml`. External MCP servers are added from Settings and stored in the database. Values the web UI can change live in the database. Secrets come from the environment. Locally, `.env` at the repository root is loaded with godotenv; a variable already set in the environment is left unchanged.
- **Store.** `shared/store` is the only package that runs SQL against Donna tables. Call sites use methods such as `store.ListCaptures()`. Where a row matches an HTTP schema, store uses `shared/apitypes`.
- **Component boundaries** (spec §3.2) are enforced by `depguard`. The agent loads the thread and stores the round through `store` and the shared capture, clarification and plan packages, and reaches tools through `tools.Reader`, which refuses impure tools. Only Core uses `tools.Executor`. Each process `main.go` wires that process.
- **Tools** (spec §8.4). Every agent tool is an MCP tool, used under its server's own name and schema. Core, Agent and the clients contain no code for a particular tool or service. Prefer a service's own MCP server, added from Settings; otherwise add one of Donna's HTTP MCP servers. A tool is impure unless it only reads or computes. Never retry an impure call automatically. A read that sends private data elsewhere is impure. Catalogue name, note and tool classification for Donna's own servers live in `shared/servers/`; `servers.RegisterOwn` registers them from the api and agent processes. The JavaScript MCP server is TypeScript in `js-mcp/`, reached over streamable HTTP. Memory MCP is the `memory` process, also streamable HTTP. Follow-ups MCP is served by the `api` process at `followups.url`. Local and production Compose both run the `donna-js-mcp` image. That image and `npm test` in `js-mcp/` need Node 24 or later.
- **Robots** use the main HTTP API. A robot JWT may call only the operation IDs stored on that robot. An account JWT may call every authenticated operation. Captures can be created via the API.
- **Jobs** use River, only through `shared/jobs/`. Enqueue in the same transaction as the write that causes the job.
- **Time**: store `timestamptz`, compute in the capture's IANA zone. The capture clock is in the thread (spec §8.11).
- **Tests**: standard `testing` package, with `github.com/stretchr/testify` `assert` and `require`. Use `require` when the rest of the test cannot continue; use `assert` otherwise. Prefer a `<package>_test` package so tests exercise exported behaviour. Use a same-package test only when the logic is complex enough that testing it through the exported API would be awkward or incomplete; record each remaining same-package test and why in the ticket Notes. Depend on interfaces at the call site. In tests, use an existing dedicated fake (`inference.FakeChat`, `inference.FakeEmbedding`, `attachments.MemoryStore`) or a mock generated by mockery (`.mockery.yml`, run with `go generate ./...`). Do not add new hand-rolled stubs, and do not inject behaviour by swapping unexported package variables or other test-only hooks. Tests that need Postgres use the shared helper, never a developer database. Locally the helper starts testcontainers-go with the pgvector image. In CI it uses `TEST_DATABASE_URL` pointing at a throwaway pgvector service. Check pipelines run on pull requests, so they use a Woodpecker service container for Postgres. The tag pipeline mounts the agent Docker socket only in the image publish step. CI runs `go test -p 1 ./...` so packages share that server one at a time: pull visibility uses the cluster-wide snapshot xmin. The LLM, embeddings, MCP servers and attachment blob store are faked in tests; nothing external is called.
- **CI Go cache**: the Woodpecker `backend` step mounts `/var/cache/woodpecker/donna/go-mod` and `/var/cache/woodpecker/donna/go-build` from the agent. That needs trusted volumes. Lint, generate, test and migrations run in that one step so they share the cache.
- **Lint**: golangci-lint is pinned in `golangci-lint.mod` and `golangci-lint.sum`, separate from the application module, and run with `go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./...`. `.golangci.yml` enables `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, `testifylint`, `depguard` and `wsl_v5`, and excludes generated API code and mockery output. `depguard` enforces the component boundaries in spec §3.2: the agent loop may import only agent, captures, clarifications, plans, attachments, media, inference, jobs, tools and store; `shared/memory` may import only memory, inference, jobs, store and `shared/servers/memory`; only process mains may import the agent loop; only process mains, tools wiring, the memory MCP, the follow-ups MCP and `shared/servers` may import `servers`.

## Database

Goose through the `./migrate-local` wrapper, which loads `.env`. The goose CLI is pinned as a Go tool at the repository root.

1. Edit `database/schema.sql` to the desired state. One of Donna's MCP servers that needs tables keeps them in a Postgres schema named after it.
2. Add a new SQL file in `database/migrations/` (`NNNNN_name.sql`) with `-- +goose Up` and `-- +goose Down`. Wrap PL/pgSQL in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
3. `./migrate-local up` (and `./migrate-local status`).

Never edit an applied migration; write a new one. The dev database image must include pgvector. River's tables live in the `river` schema and are managed by `rivermigrate`, not goose.

## Web conventions

- TypeScript 7, Vite and React in `web/`. Routing is TanStack Router with the route table in `web/src/router.tsx`. Server state is TanStack Query. UI components are Flowbite React with a plain serif theme and sharp corners in `web/src/theme.ts` and `web/src/index.css`. Shared helpers such as settings and inbox formatting live in `web/src/lib/`.
- Pages live in `web/src/pages/`. Each page has a directory with `index.tsx` for the page and any page-only components beside it. A component used by more than one page lives in `web/src/components/`. One React component per file.
- Orval generates query hooks from `api/openapi.yaml` into `web/src/api/generated.ts`. Do not edit that file. The axios mutator in `web/src/api/mutator.ts` adds the access JWT and uses the page origin. Vite and the production web container proxy `/api` to the api process.
- The web app is online-first and talks only to the HTTP API. Render every tool call the same way, from its summary, tool, arguments, status and result. The iOS app follows the same rule.
- oxlint lives in `web/`. There is no automated web test suite. Verify web changes with the Cursor browser tool. Local `make dev` keeps a development account whose password is `donna-local-dev`; log in with that password for logged-in checks. That account is local only and is not used in production. Regenerate the client with `npm run generate` in `web/` (or `make generate`). Commit `web/.flowbite-react/config.json`, `init.tsx` and `.gitignore`. The generated `class-list.json` is ignored; Vite writes it on `dev` and `build`.

## iOS conventions

- Swift 6, SwiftUI, minimum iOS 26. The Xcode project is generated with XcodeGen from `ios/project.yml`; don't commit hand edits to `.xcodeproj`.
- GRDB for the local database in the App Group container. All UI reads from the local database; only the sync engine talks to the network.
- The API client is generated from `api/openapi.yaml` with Swift OpenAPI Generator.
- Render every tool call the same way, from its summary, tool, arguments, status and result.
- Tests use Swift Testing. Run them with `xcodebuild test` on a simulator.

## Checks

Run before finishing any change:

- Backend: `go generate ./... && go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./... && go test -p 1 ./...`
- JavaScript MCP server: `npm ci --prefix js-mcp && npm test --prefix js-mcp` when `js-mcp/` changed
- Scripts: `npm ci --prefix scripts && npm test --prefix scripts` when `scripts/` changed
- Database: `./migrate-local up` on an empty database, then `./migrate-local status`, when migrations changed
- Web: `cd web && npm ci && npm run lint && npm run build` when web code changed. Verify user-visible web changes with the Cursor browser tool, logging in with the local development account when the screen needs it.
- iOS: `cd ios && xcodegen && xcodebuild test -scheme Donna -destination 'platform=iOS Simulator,name=iPhone 17'` when iOS code changed. iOS tests run locally; Woodpecker has no macOS agent.
- Evals: `go run ./agent/cmd/eval` when the eval runner exists and prompts, the turn schema, validation or a tool server changed (needs a reachable model; say so if you couldn't run it)

These commands are created by the early tickets; until a ticket exists, skip its check and say so.

## Open source and private data

The repository is public on GitHub under Apache-2.0 (spec §2.4); don't add GPL or AGPL dependencies. Never commit personal data or secrets: real names, addresses, host names, domains, IPs, API keys, tokens, real brain dumps or the user's notes. Use invented examples in docs, tests and fixtures; real-capture eval cases go in `DONNA_EVALS_PRIVATE_DIR`, outside the repository. If you spot personal data already committed, tell the user.

## Git and CI

Don't commit or push unless the user asks. CI is Woodpecker (`.woodpecker/`); releases go to GitHub Releases and GHCR (see `RELEASING.md` once ticket 007 exists). Pull requests carry exactly one change-type label: `security`, `feature`, `fix`, `docs`, `test`, `deps` or `chore`.
