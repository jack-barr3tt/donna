# Local development

This file is for working on this repository. Deploying Donna is in [`deploy/README.md`](deploy/README.md).

Run `make` from the repository root to list targets. Copy `.env.example` to `.env` before starting. The api, agent and memory processes and `./migrate-local` read that file, and leave a variable that is already set.

Air and `make api` load `config.example.yaml`. Set `DONNA_CONFIG` to another file, or add a local `config.yaml` at the repository root, to use that instead. `config.yaml` is gitignored. `DONNA_CONFIG` wins over both files. `server.public_url` defaults to `http://127.0.0.1:5173`; OAuth authorization servers redirect to `{public_url}/api/tools/oauth/callback`. OAuth setup shows that callback URL with a copy button. Donna stores the refresh token and renews the access token automatically. Authorization requests ask for offline access and consent so the authorization server issues a refresh token on reconnect. If a reconnect omits a new refresh token, Donna keeps the stored one. A temporary refresh failure leaves the stored tokens in place so the next call can retry.

Attachment bytes are stored in RustFS. `storage.endpoint` defaults to `http://127.0.0.1:9000`. Set `STORAGE_ACCESS_KEY` and `STORAGE_SECRET_KEY` in `.env` to the same values Compose uses for local RustFS. Uploads larger than `storage.max_bytes` are rejected.

The memory process listens on `memory.listen` (default `127.0.0.1:8092`) and is reached at `memory.url`. The api process serves the follow-ups MCP server on `followups.listen` (default `127.0.0.1:8093`) and it is reached at `followups.url`. The api process also serves the catalogue lookup MCP server on `catalogue.listen` (default `127.0.0.1:8094`) and it is reached at `catalogue.url`. mcp-runner listens on `mcp-runner.listen` (default `127.0.0.1:8095`). The api process asks it at `mcp-runner.url` to start local stdio servers. Those servers are stored and reached as streamable HTTP.

## Prerequisites

- Go (the version in `go.mod`)
- Node.js 22.19 or later, and npm
- Docker with Compose
- tmux (`brew install tmux` on macOS)
- A copy of `.env` with `DATABASE_URL` pointing at `127.0.0.1:5433`, `STORAGE_ACCESS_KEY` / `STORAGE_SECRET_KEY` matching local RustFS, `ENCRYPTION_KEY` set to 32 bytes as hex (`openssl rand -hex 32`) so Manage can store chat, summary and embedding API keys, and `DONNA_JWT_SECRET` set to at least 32 bytes (`openssl rand -hex 32`)

Air is run with `go run`, so a separate install is not required.

## Start the stack

`make dev` starts Postgres, RustFS, the JavaScript MCP server and mcp-runner, applies migrations, and creates a tmux session named `donna`. The `memory` window runs Air for the memory process on `http://127.0.0.1:8092`. The `api` window runs Air for the api process on `http://127.0.0.1:8080`. The `agent` window runs Air for the agent process. The `web` window runs the Vite dev server on `http://127.0.0.1:5173` and proxies `/api` to the api process. If the session already exists, `make dev` attaches to it.

`make dev` fails if tmux is missing, if npm is missing, or if `.env` is missing. The JavaScript MCP server runs in Docker and listens on `http://127.0.0.1:8091`. After changing files in `js-mcp/`, run `make js-mcp` to rebuild it. mcp-runner runs in Docker and listens on `http://127.0.0.1:8095`. After changing mcp-runner files, run `make mcp-runner` to rebuild it.

In the session, switch windows with `Ctrl-b` then `n` or `p`, or `Ctrl-b` then `0` (`memory`), `1` (`api`), `2` (`agent`) or `3` (`web`). `Ctrl-b` then `d` detaches and leaves the processes running. `make stop-tmux` kills the session. `make down` stops Compose. `make stop` does both.

`make deps` starts Compose and waits until Postgres, RustFS, the JavaScript MCP server and mcp-runner are healthy. `make postgres` starts only Postgres. `make rustfs` starts only RustFS. `make js-mcp` rebuilds and starts only the JavaScript MCP server. `make mcp-runner` rebuilds and starts only mcp-runner. `make migrate` runs `./migrate-local up`. `make api` runs Air for the api process without tmux. `make agent` and `make memory` do the same for those processes. `make web` runs the Vite dev server without tmux. `make generate` regenerates `shared/apitypes/types.go` from `api/schemas.yaml`, `api/server/gen.go` from `api/openapi.yaml`, and `web/src/api/generated.ts` from the same spec (`npm run generate` in `web/`).

Postgres listens on `127.0.0.1:5433`. The user, password, and database are `donna`. RustFS listens on `127.0.0.1:9000` (console on `9001`). The JavaScript MCP server listens on `127.0.0.1:8091`. The memory process listens on `127.0.0.1:8092`. The follow-ups MCP server listens on `127.0.0.1:8093`. The catalogue lookup MCP server listens on `127.0.0.1:8094`. mcp-runner listens on `127.0.0.1:8095`. Local Compose uses access key `donna` and secret `donna-local-secret`. Named volumes keep data across `make down`.

`GET /api/health` needs no token. It reports process status, whether Postgres is reachable, and whether the chat, summary and embedding URLs answer a probe. Inference being down still returns 200 with `status: degraded`, so new threads are still accepted while the agent job waits:

```bash
curl -sS http://127.0.0.1:8080/api/health
```

## Web app

Open `http://127.0.0.1:5173`. `make api` sets `DONNA_DEV_ACCOUNT`, so the local account password is `donna-local-dev`. Log in with that password. The browser talks to Vite, which proxies `/api` to the local api process, including the Chat WebSocket. After login, set chat, summary and embedding URLs, keys, models and vision on Manage. Manage Usage has Tokens and Tools. Tokens shows recorded chat and embedding token counts for the last seven days, including a chart of tokens over time split by purpose. Tools shows MCP server and tool call counts for the same range, including a chart of calls over time. The tables list every stored server and tool, including those with no calls in the range. A By server / By tool toggle switch changes both the chart and the table.

Threads, memories, follow-ups, recent inference calls, registry category lists and registry search take `limit` (default 50, maximum 200). Threads, memories, follow-ups and recent inference calls also take an opaque `cursor` and return the next `cursor` when another page exists. Each of those pages includes `total` for the matching rows; recent inference calls use `recent_total`. Threads are newest first. `GET /api/threads` also takes `status` to keep only threads in that state. Registry category lists and search take `offset` (default 0) and return `has_more` and `total`. Tools, robots, robot endpoints, inference models and registry home return the complete list. `GET /api/sync/pull` keeps its existing `since` and `limit` cursor.

The web app ships `manifest.webmanifest` with `start_url` and `scope` set to `/`, so an installed iOS Home Screen app keeps in-app routes in standalone mode. iOS reads the manifest when the icon is added; after a manifest change, remove and re-add the Home Screen icon. In a browser tab the menu bar shows the Donna brand. An installed standalone, fullscreen, or Home Screen window omits that brand.

Scratchpad is dump-and-forget. Send submits the whole note, including any attached JPEG, PNG or HEIC images. The agent is told those threads are unattended: look up what it needs, then finish with an impure plan or questions, and if the note needs no action, ask whether the user wants anything done. After the work is finished, or after the user has answered, it may use done. Chats marks new threads with `metadata.ui = chat` so the agent may use done when appropriate. Leaving the scratchpad starts a short idle wait; returning before it elapses keeps the note, and staying away submits it. Chats is one thread at a time: the Chats tab opens `/chats`, the first Send creates the thread and moves to `/chats/$threadId`, later Sends post a user message on that same thread, and that URL keeps the thread after refresh. Scratchpad and Chats can attach images from the picker, paste or drop; Donna stores them on the user message they were sent with and, when vision is on, shows them to the chat model. A drawer on Chats, opened and closed with a floating chevron, lists threads newest first, loading the next page as the list is scrolled, grouped by capture day as Today, Yesterday, a weekday name for the rest of the current week, or dd/mm/yyyy. New chat stays at the top of that list. Each row shows the thread summary, or the first 80 characters of the first message when no summary exists yet. Existing chats without a summary keep that first-message fallback. `make api` and `make agent` set `DONNA_THREADS_SUMMARIES=false`, so those processes skip AI summaries and Chats uses that first-message fallback. Selecting a row opens that thread. `/history` redirects to `/chats`. `/chat` and `/chat/$threadId` redirect to the matching `/chats` URL. While the thread is queued, thinking, or otherwise busy, the status line shows a spinner and Send becomes a Stop button that dismisses the thread. When a thread fails, Chats shows the status reason. When the agent turn limit pauses a thread, Chats asks whether the agent should keep going and offers Continue. Before each agent turn Donna searches memory for themes related to the user's text and adds those hint words to the thread prompt, without the memory text itself. It also ranks enabled tools against that text and includes the description, note and schema for the top matches. If the rendered prompt is over `agent.context_max_tokens`, Donna stops without calling the model and fails the thread with that reason. Stop is unavailable while approved tools are executing. Chats renders messages, agent summaries, and question prompts as Markdown, including links, lists, and code. A chat message taller than 16rem is cut off, with Show more to expand it and Show less to collapse it again. Review uses the same clamp and wrapping for the first user message and plan summary. Tool call boxes stay within the review card, and argument JSON wraps. A tool call waiting for approval opens its accordion by default; approved or rejected calls stay closed. When `threads.summaries` is true (the default), Donna writes an initial AI summary when the first message is stored, then refines it after the thread has no outstanding review items and has been idle for `threads.summary_idle` (default one hour). If an MCP server pauses a tool call to ask for a one-shot Allow once confirmation, Donna answers Allow once and retries the same call. Review shows questions, approvals, and any unavailable MCP servers one at a time. An approval on a tainted thread says that auto-approve does not apply. Skip stays on the left of the bottom bar. Submit answers or Approve all sits on the right when that action applies. While a server is down, the agent and execute queues stay paused. Manage holds tools, the registry, robots, inference, usage, memory and follow-ups. Memory, follow-ups, usage recent calls, and registry category and search lists load the next page as they are scrolled. `/settings/tools` is where those servers are restored. `/settings/registry` browses the mcp.tc catalogue (`registry.url`): each category shows its six most popular servers Donna can add, `/settings/registry/$category` opens that category’s full popularity-sorted list of those servers, and search finds matching servers, including listings Donna cannot add. Adding a remote streamable HTTP or SSE server uses the same probe, auth and classify steps. Adding a local npx or uvx server opens a command, args and env form, then probe and classify. A manual MCP URL or local command can still be added with the setup wizard. Probe suggests an auth method. The user can keep that suggestion or choose no auth, a bearer token, or OAuth, including after the server is saved. The Chats page opens `GET /api/threads/{id}/live`, sends the access JWT as the first message, and replaces the thread with each Thread snapshot. If the WebSocket is down, the page polls `GET /api/threads/{id}` until the socket connects again. Writes stay on the HTTP API.

## Account login

Local `make api` creates the account if needed and sets its password to `donna-local-dev`. Production leaves `DONNA_DEV_ACCOUNT` unset: the first visit creates the account, and later visits log in. The browser keeps the refresh token and holds the access JWT in memory.

`GET /api/auth/status` reports whether setup is still required. `POST /api/auth/setup` and `POST /api/auth/login` take `{"password":"..."}` and return `access_token`, `refresh_token` and `expires_in`. Send the access token as `Authorization: Bearer <access_token>` on every route except `/api/health`, the `/api/auth` routes, and the Chat WebSocket. `GET /api/threads/{id}/live` upgrades without a Bearer header; the first client message is `{"access_token":"<account access JWT>"}`. After a valid account token the server sends the current Thread JSON, then a full snapshot after each change to that thread. Robot tokens are not accepted on the socket. If the socket cannot stay open, the Chat page polls `GET /api/threads/{id}` until it reconnects. `POST /api/auth/refresh` with `{"refresh_token":"..."}` returns a new pair and invalidates the previous refresh token. `POST /api/auth/logout` with the current refresh token revokes it.

## Tests

From the repository root:

```bash
go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...
go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint fmt . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...
go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...
go test . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...
```

`golangci-lint fmt` applies `gofmt` and `goimports`. `golangci-lint run` fails if Go files are not formatted that way. CI runs the same lint command.

From `js-mcp/`:

```bash
npm ci
npm test
```

From `web/`:

```bash
npm ci
npm run lint
npm run build
```

Production images and the host Compose file:

```bash
sh scripts/check-images.sh
```

Tests that need Postgres start their own pgvector container with testcontainers. Do not point `go test` at the Compose database. CI sets `TEST_DATABASE_URL` to a throwaway pgvector service instead, and runs `go test -p 1 . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...`. Attachment tests point `S3Store` at an in-process S3 server and do not call the Compose object store. `js-mcp` tests need Node 24 or later, and a C++ compiler if `isolated-vm` has no prebuild for the platform.

Release tags and `scripts/tagbump` are described in [`RELEASING.md`](RELEASING.md).
