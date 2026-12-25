# Donna: specification

Donna turns unstructured brain dumps (text, voice and photos) into calendar events, tasks, notes and other actions. The user captures something; an AI agent works out what to do about it, asks when it is unsure, and proposes actions that run once the user approves them or a rule allows them.

Donna has four components and its clients:

| Name | What it is |
| --- | --- |
| **Donna Core** | The HTTP API, user decisions, approvals, and the execution of approved plans. Runs in the `api` process |
| **Donna Agent** | A language model in a loop with one goal per capture: work out the right action. It reads through pure tools, loads the thread, and stores the round, including any plan or questions |
| **Donna Tools** | The MCP servers the agent can use, and the catalogue that marks each tool pure or impure |
| **Donna Memory** | What Donna knows about the user. The agent reaches it over MCP; the user reaches it through Core's API |
| **Clients** | The web app first, then the iOS app. They talk only to Core |

The web app is built first. The iOS app is built after the web client is complete, evals and tracing are done, and the home GPU server is deployed; it adds instant offline capture on the phone. Inference defaults to self-hosted models; the user can instead point chat and embeddings at OpenAI with their own API key and choose the models independently.

Status: draft, 2026-12-22. Implementation is tracked in [`docs/tickets/`](tickets/README.md); agent conventions are in [`AGENTS.md`](../AGENTS.md).

## 1. Goals and non-goals

Goals:

- Capture from the web app (text and images) and, once the iOS app exists, in under three seconds with or without signal (text, voice, photo, share sheet, Action Button, Siri).
- The agent works asynchronously. Nothing at capture time asks the user to decide anything.
- Questions are queued, answerable at any time, and resume the agent when answered. They can take several rounds. On iOS they are also answerable offline.
- Donna acts through the user's existing tools rather than replacing them. It does not require a tasks service, a calendar or a notes store.
- Donna can schedule its own follow-ups ("check in two days whether that task is done").
- A new external tool server is added from Settings, without changing Core, Agent or the clients.
- Everything Donna does is logged and explained, and runs only when the user or a rule the user set has approved it.
- Inference runs on hardware the user owns by default. The user can instead point chat and embeddings at any OpenAI-compatible URL, including OpenAI with their own API key, and pick the models separately.

Non-goals:

- Being a to-do app, calendar or notes app. Vikunja (with mDone on iOS), Google Calendar and Obsidian remain the places to view and manage those.
- Multi-user support. Donna is single-tenant; the schema does not carry a `user_id`.
- Real-time chat with the agent.

## 2. Decisions

| Area | Decision | Reason |
| --- | --- | --- |
| Components | Three Go processes: `api`, `agent` and `memory`. Core, Agent, Tools and Memory meet through shared packages, Postgres and HTTP MCP, with import rules enforced by lint | Each process has its own directory. A capture and its agent job still commit in one transaction because every process shares Postgres. See 3.2 |
| Backend | Go, Fiber v3, `oapi-codegen` (OpenAPI-first), pgx | Typed API shared with the web and iOS clients. Fiber v2 is deprecated. |
| Store | One `shared/store` package runs every SQL operation against Donna tables | Call sites use methods such as `store.ListCaptures()`. Where a row matches an HTTP schema, store uses the OpenAPI model from `shared/apitypes`. |
| Configuration | `config.yaml` loaded with Viper into a typed struct; secrets from the environment | See 2.3 |
| Database | PostgreSQL with pgvector in the VPS Compose stack, goose migrations | One database for data, jobs and search; pgvector for memory and note search. goose is MIT-licensed and manages extensions, sequences and triggers without a paid tier |
| Attachment storage | Self-hosted RustFS on the VPS, S3 API | Apache-2.0 object storage for voice, images and files; Donna talks to it with the AWS SDK for Go. Access keys come from the environment |
| Job queue | River (Postgres-backed), open-source edition | See 2.1 |
| LLM client | `openai-go` with a custom base URL | Self-hosted OpenAI-compatible servers and OpenAI itself; this is the model abstraction (2.2). Each URL's API key is entered in Settings. The HTTP client adds that key, because `openai-go` v4 will not attach credentials to remote HTTP |
| Agent shape | A loop of turns. Each turn is exactly one of: pure calls, a plan of impure calls, questions, or done | Reads never interrupt the user; everything needing approval arrives together. See 8.1 |
| Plans | All calls in a plan are independent and run together. Sequential work takes several rounds | No dependency tracking between calls, and the agent sees real results before its next step |
| Tools | Every tool is an MCP tool, seen by the agent under the server's own name and schema. Config allow-lists each tool and marks it pure or impure. The catalogue uses the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk`) over streamable HTTP | No mapping layer to maintain. See 8.4 |
| Approval | Each impure tool is `manual` or `auto` | See 8.6 |
| Undo | The user asks for a reversal and the agent plans it, with approval | MCP has no undo; the agent already has the tools and the call's result. See 8.6 |
| Tasks | Whatever tasks service the user configures; the default example is Vikunja through its own MCP server. Viewed on iOS with mDone | Native offline iOS client, local reminders, no subscription |
| Calendar | Whatever calendar the user configures; the default example is Google's Calendar MCP server | Existing calendar |
| Notes | Whatever notes MCP server the user configures; the default example is Obsidian through its Local REST API MCP endpoint | See 8.5.5 |
| Web search | Whatever web MCP server the user configures | Results untrusted. See 8.5.6 |
| Memory | Postgres tables with hybrid search, one service with two entrances: an MCP server for the agent and Core's API for the user | See 8.7 |
| Embeddings | Default: EmbeddingGemma 300M on the home server's CPU. Optional: OpenAI embeddings with the user's API key and a chosen model | See 9.2 |
| Prompts | One template file per prompt, Go `text/template`, embedded in the binary, versioned by content hash | See 8.12 |
| Tracing | OpenTelemetry spans from the Go service; a trace UI (MLflow or Phoenix) is optional | See 8.12 |
| Web client | TypeScript 7, Vite, React, TanStack Router and Query, Flowbite React, Orval query hooks from `api/openapi.yaml`. In development Vite serves the app and proxies `/api` to the local api process. In production the `donna-web` container serves the built files and proxies `/api` to `donna-api` | Built first. Online-first |
| iOS client | Native SwiftUI, GRDB, project generated with XcodeGen, API client generated with Swift OpenAPI Generator | Built after the web app is complete. Background uploads, App Intents and share extension are needed for offline-first capture |
| Inference | Default: llama.cpp `llama-server` with Bonsai 27B (Q2_0, with its vision projector). Optional: OpenAI with the user's API key; chat and embedding models chosen separately | See 9.1, 9.2 |
| Inference hardware | A GPU server at home for the default self-hosted path; not required when chat and embeddings both use OpenAI BYOK | See 9.5 |
| Transcription | On device only, Apple SpeechAnalyzer `SpeechTranscriber` | See 9.3 |
| Notifications | App icon badge only (count needing attention); silent pushes for sync | No banners at this stage |
| Network | VPS and home server on the same Tailscale tailnet | Self-hosted inference is never exposed publicly. OpenAI BYOK calls `api.openai.com` over HTTPS |
| Hosting, CI and releases | Public GitHub repository; Woodpecker CI; images on GHCR; GitHub Releases; change-type labels and `scripts/tagbump` | Built in the open; see 2.4 |
| Licence | Apache-2.0, from the first commit | Permissive with a patent grant; compatible with App Store distribution and with every dependency so far |

### 2.1 River

River is a job queue library for Go that stores jobs in the Postgres database Donna already uses. Compared with a broker such as RabbitMQ it gives transactional enqueue (a capture and its agent job are inserted in one transaction), built-in retries, scheduled jobs, unique jobs and snoozing, and no extra service to run. RabbitMQ would suit high volume, many consumers in several languages or fan-out; Donna has one producer, one consumer and a few hundred jobs a day.

River is open core. The open-source edition is MPL-2.0 on GitHub; released versions cannot be withdrawn and can be forked. River Pro ($125/month) adds workflows, sequences, concurrency limits, durable periodic jobs, encrypted jobs and a few others. Donna does not need them:

- Approval waits live in Donna's own `plans` and `tool_calls` tables, not in River workflows.
- One inference job at a time is a dedicated queue with `MaxWorkers: 1`. Agent jobs use the `agent` queue, embedding jobs use the `embed` queue, and Core workers use River's default queue.
- Follow-ups (8.9) are rows in Donna's tables plus an ordinary scheduled River job; periodic jobs (retention purge) are idempotent, so the non-durable open-source scheduler is enough.
- Job args never carry secrets.

All River usage sits behind `shared/jobs/`, so replacing it would touch one package. River's tables live in a separate Postgres schema (`river`), managed by `rivermigrate` at startup. Goose does not manage that schema.

### 2.2 Model and tool independence

- **Model**: the agent uses the OpenAI-compatible chat completions and embeddings APIs. llama.cpp, vLLM, Ollama, MLX servers and OpenAI all speak them, so each base URL and model is a Settings change.
- **Tools**: the Model Context Protocol (MCP). When a service has an MCP server that does what Donna needs, Donna uses it. Otherwise Donna ships one.

Donna runs its own agent loop, so it controls the model choice and the approval flow.

### 2.3 Configuration

Static settings live in `config.yaml`, loaded with Viper at startup and unmarshalled with `UnmarshalExact` into a typed `Config` struct, so an unknown or misspelt key fails startup instead of being ignored. Viper's key delimiter is `::` rather than `.`, so map keys that contain a dot stay intact. Every key can be overridden by an environment variable with the `DONNA_` prefix (`DONNA_AGENT_MAX_ROUNDS=6`). Secrets (database URL, API keys, OAuth client secret, encryption key, JWT signing secret, and RustFS access key and secret) come from the environment. Locally they are loaded from `.env` at the repository root with godotenv; a variable already set in the environment is left unchanged. The struct is validated after loading (ranges, required URLs). `server.public_url` is the public origin of Donna. Clients call the HTTP API at `{public_url}/api`. It is the origin of the MCP OAuth redirect and of Donna's Client ID Metadata Document. `memory` holds retrieval settings and the memory MCP listen address and URL. `js` holds the JavaScript MCP server URL and the sandbox limits. `followups` holds follow-up limits and the follow-ups MCP listen address and URL. Changes take effect on restart; there is no hot reload.

Settings the user changes from the app live in the database. That includes external MCP servers and their tool classification, tool approval rules, the chat and embedding base URLs, models, keys and vision. A chat or embedding API key, a bearer token or an OAuth secret entered in Settings is encrypted at rest with `ENCRYPTION_KEY` and is never returned to a client. Until Settings has been saved, chat and embeddings use the built-in self-hosted defaults. Adding or changing an external MCP server takes effect without a restart.

```yaml
server:
  listen: ":8080"
  public_url: http://127.0.0.1:5173

storage:
  endpoint: http://127.0.0.1:9000
  bucket: donna
  region: us-east-1
  max_bytes: 52428800          # 50 MiB

sync:
  push_batch_limit: 100
  pull_limit: 500

inference:
  llm:
    timeout: 10m
  embedding:
    dimensions: 768              # stored vector size; OpenAI v3 models are asked for this many dimensions

agent:
  max_rounds: 10              # rounds before a capture pauses and asks the user to continue
  max_calls_per_plan: 10
  max_questions_per_round: 4
  max_pure_turns: 20          # pure turns in one round
  max_pure_calls_per_turn: 10
  tool_result_max_tokens: 2000
  context_max_tokens: 24000   # once reached, the agent must plan, ask or finish
  image_max_edge_px: 1024

memory:
  search: hybrid              # hybrid or fulltext
  retrieval_top_k: 15
  pinned_token_budget: 1500
  listen: "127.0.0.1:8092"
  url: http://127.0.0.1:8092/mcp

js:
  url: http://127.0.0.1:8091/mcp
  timeout: 2s
  memory_bytes: 134217728     # 128 MiB
  max_output_bytes: 65536

followups:
  max_chain_depth: 3          # follow-ups created by follow-ups
  max_delay: 2160h            # 90 days
  listen: "127.0.0.1:8093"
  url: http://127.0.0.1:8093/mcp

retention:
  audio_after_resolved: 168h
  images_after_resolved: 0    # 0 keeps them
```

### 2.4 Open source and private data

Donna is open source under Apache-2.0 from the first commit and developed in a public GitHub repository, with CI on Woodpecker, container images on GitHub Container Registry (`ghcr.io/<owner>/donna`) and release notes on GitHub Releases.

Nothing personal goes into the repository:

- `config.yaml`, `.env`, deploy host names, domains and paths stay on the hosts or in Woodpecker secrets. The repository has `config.example.yaml`, `.env.example` and generic deploy templates with placeholders.
- Eval cases built from the user's real brain dumps live in a private directory outside the repository, set with `DONNA_EVALS_PRIVATE_DIR`; the eval runner (10) reads both. Public cases are synthetic.
- Examples in docs, tests and fixtures use invented people, places and data.
- Woodpecker never exposes secrets to pull request pipelines from forks, and fork pipelines need maintainer approval. Only tag pipelines on the main repository can publish images or deploy.
- Check pipelines run lint, generate, test and migrations in one Go step, with the module and build caches mounted from the agent. The JavaScript MCP server tests run in a separate Node 24 step.
- Tag pipelines install `scripts/` dependencies, then decide whether to publish the image with `scripts/release-publish.mjs`. A failure fails the tag pipeline.

## 3. Architecture

```mermaid
flowchart LR
  WEB[Web app] <-->|HTTP API| API[api process]
  IOS[iOS app] <-->|push ops, pull changes| API
  ROBOT[Robot API] -->|create capture| API
  API --> PG[(Postgres + pgvector)]
  AGENT[agent process] --> PG
  MEM[memory process] --> PG
  API -->|River jobs| PG
  AGENT -->|agent queue| PG
  MEM -->|embed queue| PG
  AGENT -->|pure MCP| CAT_A[tools catalogue]
  API -->|impure MCP| CAT_C[tools catalogue]
  CAT_A --> MEM
  CAT_C --> MEM
  CAT_A --> JS[js-mcp]
  CAT_C --> JS
  CAT_A --> EXT[External servers]
  CAT_C --> EXT
  AGENT -->|Tailscale or HTTPS| LLM[Chat model]
  MEM --> EMB[Embedding model]
```

### 3.1 Deployment

VPS:

- `postgres` container: pgvector Postgres, data on a volume, reachable only on the Compose network as `postgres:5432`.
- `donna-api` container: the HTTP API under `/api`, plan execution and Core workers. `config.yaml` and `.env` are mounted read-only. It joins the Compose network, publishes no host port, talks to Postgres at `postgres:5432`, RustFS at `http://rustfs:9000`, the JavaScript MCP server at `http://js-mcp:8091/mcp` and the memory MCP server at `http://donna-memory:8092/mcp`, and calls out to the URLs Settings and `config.yaml` name: public HTTPS such as Google Calendar, APNs and OpenAI, tailnet services such as self-hosted inference and embeddings, and other services the user hosts. Tailnet traffic uses the VPS Tailscale install. A service published on the VPS is reached as `host.docker.internal`.
- `donna-web` container: the built web app. It serves the SPA, proxies `/api` to `donna-api:8080`, and publishes HTTP on localhost `DONNA_PORT` (default `8080`) for the reverse proxy.
- `donna-agent` container: the agent loop and the agent-queue worker. It talks to Postgres, the memory MCP server, the JavaScript MCP server, external MCP servers and the chat model. It publishes no host port.
- `donna-memory` container: the memory MCP server and embedding workers. It talks to Postgres and the embedding model. It stays on the Compose network and publishes no host port.
- `js-mcp` container: the JavaScript MCP server, `config.yaml` mounted read-only. It stays on the Compose network and publishes no host port.
- RustFS container: S3 API for attachment objects, data on a volume. Access keys come from the host environment. The API and console stay on the Compose network, not the host or the public reverse proxy.
- Tailscale on the host, logged into the same tailnet as the home server.
- Reverse proxy terminates TLS for `donna`.

Donna's deploy stack runs the api, agent and memory processes, the JavaScript MCP server, Postgres and RustFS. External services (Vikunja, Google Calendar, a notes MCP server, a web MCP server, mail) are hosted separately. MCP servers the user adds are reached through Settings. Donna does not ship Compose files or runbooks for those services.

Home server (a Linux machine with an NVIDIA GPU; 9.5), used for the default self-hosted chat model and for self-hosted embeddings:

- `llama-server` serving the chat model and its vision projector on the GPU, tailnet only.
- A second `llama-server` serving the embedding model on the CPU.

Moving inference only changes the matching `base_url`. Chat and embeddings each have their own URL in Settings (9.1, 9.2), so either can point at OpenAI while the other stays on the home server. If both point at OpenAI, the home GPU server is not required. If embeddings are unreachable, search falls back to full-text.

The production Go image is built from `deploy/Dockerfile` and contains the api, agent and memory binaries, goose and migrations. Compose runs that image as `donna-api`, `donna-agent` and `donna-memory`, each with its process name as the command. The web app is built from `deploy/Dockerfile.web`. The JavaScript MCP server is built from `deploy/Dockerfile.js-mcp`. The api container entrypoint applies pending goose migrations, then starts the api process. `scripts/deploy.sh` applies migrations with the new image before replacing the running containers, so a failed migration leaves the previous containers up. The compose file and [`deploy/README.md`](../deploy/README.md) use placeholders; host names, domains and secrets stay on the VPS or in Woodpecker.

The web app and the phone talk only to the VPS. The reverse proxy forwards to `donna-web`, which serves the SPA and proxies `/api` to `donna-api`. When the configured chat URL is unreachable, agent jobs snooze and resume when it is back.

Local development uses a separate Compose file (`compose.yaml`) and `make dev`: pgvector Postgres on host port 5433, RustFS on host port 9000, the api, agent and memory processes, and the web app, in a tmux session. That Compose file is not the VPS deploy file. `make api` sets `DONNA_DEV_ACCOUNT`, and startup then keeps the local account password at the value in `AGENTS.md` when `server.public_url` is loopback. Production leaves `DONNA_DEV_ACCOUNT` unset.

### 3.2 Component boundaries

| Component | Owns | May use | Must not |
| --- | --- | --- | --- |
| Core | The HTTP API, user decisions, approvals, plan execution, rules, follow-ups and sync. Runs in the `api` process | Tools (`Executor`), Memory (service), `store`, and the shared capture, clarification and plan packages | Call the chat model, or contain knowledge of a particular tool |
| Agent | The loop, prompts, turn format, turn validation, thread load and round store. Runs in the `agent` process | The chat model, Tools (`Reader`), `store`, and the shared capture, clarification, plan, attachment and media packages | Execute an impure tool, decide approval, or import Memory or a server |
| Tools | The catalogue, MCP client connections, server credentials. Each of `api` and `agent` runs a catalogue | MCP servers over streamable HTTP | Decide whether a call is approved |
| Memory | Memories, links, their search and embeddings. The MCP server and embedding workers run in the `memory` process | The embedding model, jobs, `store`, and the memory catalogue constants in `shared/servers/memory` | Know about captures beyond an opaque source ID |
| Clients | Presentation, and on iOS the offline store | Core's HTTP API | Contain code for a particular tool |

The Tools package exposes two interfaces. `Reader` lists tools and runs pure ones, and refuses an impure tool. `Executor` runs impure ones. The agent process is given only a `Reader`, so the agent has no path to a side effect that bypasses Core.

Data reaches the agent only when Core creates work for it: a capture, an answer, a finished plan, a requeue or an undo request. Core enqueues an `agent` job in the same transaction as that write. The agent process loads the thread and stores the round through `store` and the shared capture, clarification and plan packages. Core reads those rows for the HTTP API, approval and execution. A robot creates captures through the same Core service as the apps, on the main HTTP API. Every SQL operation against Donna tables goes through `shared/store`.

## 4. Repository layout

```text
donna/
  go.mod                    # one module for api, agent, memory and shared
  api/                      # HTTP API process
    main.go
    openapi.yaml            # source of truth for the HTTP API
    schemas.yaml            # OpenAPI schemas referenced by openapi.yaml
    server.cfg.yaml         # oapi-codegen config for the HTTP API
    server/                 # Fiber handlers and generated server
  agent/                    # agent process
    main.go
    loop/                   # agent loop
      prompts/              # *.tmpl prompt templates (8.12)
    cmd/eval/               # eval runner
  memory/                   # memory MCP process
    main.go
  shared/
    store/                  # every SQL operation against Donna tables
    apitypes/               # OpenAPI models generated from api/schemas.yaml
    config/                 # Config struct, Viper loading, validation
    auth/                   # account login, JWTs, robot credentials and bearer middleware
    captures/               # capture creation and status transitions
    attachments/            # upload, download, RustFS objects and retention
    clarifications/         # questions and answers
    plans/                  # plans, tool calls, rules, decisions, execution
    followups/              # scheduled follow-ups (8.9)
    sync/                   # push/pull implementation, op and pull registries
    notifications/          # APNs
    dashboard/              # e-ink renderer (phase 7)
    tools/                  # catalogue, MCP client, Reader and Executor, credentials
    servers/                # catalogue registration for Donna's HTTP MCP servers
      js/
      memory/
      followups/
    memory/                 # memory domain rules, search and embeddings
    inference/              # LLM and embedding clients, availability probe
    media/                  # image resizing for vision input
    jobs/                   # River job definitions and workers
    crypto/  secrets/  db/  telemetry/
    testdb/                 # Postgres test helper (testcontainers, or TEST_DATABASE_URL in CI)
  config.example.yaml
  .env.example
  database/
    schema.sql
    migrations/
  evals/cases/              # eval cases (YAML, with image fixtures)
  js-mcp/                   # sandboxed JavaScript MCP server, TypeScript (isolated-vm); Docker image for local and production
  web/                      # TypeScript web app (Vite, React, Flowbite); first client
  ios/                      # project.yml (XcodeGen), app, share extension, widgets, intents, DonnaKit; after the web app
  deploy/                   # VPS compose; inference/ for the home server
  scripts/
  docs/
    spec.md
    tickets/                # implementation tickets
  AGENTS.md
  DEV.md                    # local Makefile, Compose and tmux
  RELEASING.md              # tags and GitHub Releases
  Makefile
  compose.yaml              # local pgvector Postgres, RustFS and the JavaScript MCP server; not the VPS deploy file
  migrate-local
  .woodpecker/              # CI pipelines
  .github/                  # issue and pull request templates
  README.md, LICENSE
```

## 5. Data model

All IDs are UUIDs. IDs of records created on a client are generated on that client, which makes uploads idempotent.

Every record that syncs to the phone has `seq bigint`, set from the global sequence `sync_seq` by trigger on insert and update, and `deleted_at timestamptz` as a tombstone.

Capture text, runs, plans, tool calls and clarifications are retained indefinitely.

### 5.1 Tables

`captures`: one raw item from any source.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | Generated on the device, or by the server for server-side sources |
| `source` | text | `text`, `voice`, `photo`, `share`, `followup`, or `api` for a robot capture |
| `body` | text | Typed text or transcript; may be empty for a photo without a note |
| `transcript_source` | text null | `device` (kept as a column so a server-side transcriber can be added) |
| `captured_at` | timestamptz | When the user captured it, not when it arrived |
| `captured_tz` | text | IANA zone of the device at capture |
| `metadata` | jsonb | Share URL, robot-supplied fields, device, location if granted, image EXIF summary (8.8) |
| `trust` | text | `trusted` or `untrusted` (11); a follow-up inherits its parent's effective trust |
| `parent_capture_id` | uuid null | For follow-ups, the capture that scheduled them |
| `status` | text | See 5.2 |
| `status_reason` | text null | Shown in the app, e.g. the error for `failed` |
| `resolved_at` | timestamptz null | Set on entering a final state, cleared on requeue; drives attachment retention |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`attachments`: files belonging to a capture: audio from voice captures (kept for a possible server-side transcription pass), and images and files from the camera and share sheet (shown to the agent when the model has vision). Columns: `id`, `capture_id`, `kind` (`audio`, `image`, `file`), `content_type`, `bytes`, `sha256`, `width`, `height`, `storage_path`, `uploaded_at` (null until the bytes arrive), `purged_at`, `seq`, `deleted_at`. Bytes live in the RustFS bucket named by `storage.bucket`; `storage_path` is the object key (the attachment ID). Uploads larger than `storage.max_bytes` are rejected.

`agent_runs`: one round of the agent on a capture (8.1). Columns: `id`, `capture_id`, `round`, `trigger` (`capture`, `answer`, `plan_finished`, `requeue`, `undo`, `retry`, `followup`), `undo_call_id` (null unless the trigger is `undo`), `model`, `prompt_name`, `prompt_version` (content hash), `steps` (jsonb: each pure turn's calls, results and errors), `tainted` (bool: an untrusted result was read), `raw_output`, `outcome` (`plan`, `questions`, `done`, `invalid`), `summary`, `validation_errors` (jsonb), `latency_ms`, `trace_id`, `created_at`, `seq`, `deleted_at`. Pull omits `steps`, `raw_output` and `validation_errors`.

`plans`: the impure calls proposed by one run.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `run_id`, `capture_id` | uuid | One plan per run at most |
| `summary` | text | What the plan achieves, written by the agent |
| `status` | text | `awaiting_approval`, `executing`, `finished`, `cancelled` |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`tool_calls`: one impure call in a plan.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `plan_id`, `capture_id` | uuid | |
| `position` | int | Display order only |
| `server`, `tool` | text | As named by the MCP server |
| `arguments` | jsonb | Exactly what will be sent |
| `summary` | text | One plain-English line written by the agent |
| `status` | text | `proposed`, `approved`, `rejected`, `cancelled`, `executing`, `done`, `failed`, `unknown` |
| `decided_by` | text null | `user` or `rule` |
| `reject_reason` | text null | |
| `result` | text null | The tool's output, capped |
| `error` | text null | |
| `decided_at`, `executed_at` | timestamptz null | |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`clarifications`: one question in a round.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `run_id` | uuid null | The run identifies the round. Null for a requeue note stored before the capture has a round |
| `capture_id` | uuid | |
| `position` | int | Order within the round |
| `prompt` | text | |
| `kind` | text | `single_choice`, `multi_choice`, `date`, `datetime`, `confirm`, `free_text` |
| `options` | jsonb null | `[{"id": "...", "label": "...", "url": "..."}]`; `url` lets an option link to a product page or similar |
| `status` | text | `open`, `answered`, `skipped`, `superseded` |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

Every question accepts free text regardless of `kind`; the kind only decides which structured controls the app shows alongside the text field.

`clarification_answers`: Columns: `id` (from the device), `clarification_id`, `option_ids` (text[]), `value` (date or datetime, for those kinds), `text`, `skipped` (bool), `answered_at` (device time), `received_at`, `seq`, `deleted_at`. An answer needs at least one of `option_ids`, `value`, `text`, or `skipped = true`. The first answer received wins; later ones are kept but ignored.

`followups`: follow-ups Donna has scheduled for itself (8.9).

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `parent_capture_id`, `call_id` | uuid | The capture and tool call that created it |
| `run_at` | timestamptz | |
| `instruction` | text | What Donna should check or decide, written by the agent |
| `chain_depth` | int | 1 when scheduled from a user capture, parent's depth + 1 otherwise |
| `status` | text | `scheduled`, `fired`, `cancelled` |
| `capture_id` | uuid null | The capture created when it fired |
| `job_id` | bigint null | The River job that fires it |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`memories`: what Donna knows about the user (8.7). Owned by Donna Memory.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `subject` | text | Short name of what it is about, e.g. "Priya", "Dentist" |
| `content` | text | One or two sentences, e.g. "Friend from university; lives in York; birthday 14 March." |
| `tags` | text[] | |
| `pinned` | bool | Included in every prompt |
| `confirmed` | bool | True when the user stated or approved it |
| `source_capture_id` | uuid null | Opaque capture ID; Memory does not join to captures |
| `embedding` | vector(768) null | Null until embedded |
| `embedding_model` | text null | Re-embedded when the model changes |
| `search` | tsvector | Maintained from `subject`, `content` and `tags` |
| `last_used_at`, `use_count` | | Updated when a search returns it |
| `client_time` | timestamptz | Last write's client time; an older edit loses |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`memory_links`: typed relations between memories, e.g. a person and their home. Columns: `id`, `from_id`, `to_id`, `relation` (text), `created_at`, `updated_at`, `seq`, `deleted_at`. Retrieval follows links one hop.

`tool_servers`: one external MCP server added from Settings (8.4). Columns: `name` (pk), `url`, `auth` (`none`, `bearer`, `oauth`), `trust`, `note`, `enabled`, `template` (nullable), `created_at`, `updated_at`. Donna's own servers are not rows here.

`tool_server_tools`: the allow-list and classification for one tool on an external server. Columns: `server`, `tool` (together the primary key), `access` (`pure`, `impure`), `approval` (`auto`, `manual`), `enabled`. A discovered tool the user has not enabled is stored with `enabled = false` and is never offered. `GET /api/tools` includes those disabled tools so Settings can classify them.

`tool_rules`: the user's approval setting per impure tool (8.6). Columns: `server`, `tool` (together the primary key), `mode` (`auto`, `manual`), `updated_at`. A tool with no row uses the stored default for an external tool, then the default in code, then `manual`.

`tool_credentials`: bearer tokens, OAuth tokens and OAuth client secrets per tool server, encrypted at rest with AES-GCM using `ENCRYPTION_KEY`. Primary key (`server`, `name`); columns `ciphertext` and `updated_at`.

A server Donna ships that needs its own tables keeps them in a Postgres schema named after it, with goose migrations in `database/migrations/`. Core tables never reference them. `database/schema.sql` is the desired core schema; each change to it also adds a migration.

`applied_ops`: idempotency for sync pushes. Columns: `op_id` (pk), `type`, `applied_at`, `result` (jsonb).

`account`: the single user. Columns: `id`, `password_hash` (Argon2id), `created_at`.

`sessions`: one login. Columns: `id`, `refresh_token_hash`, `expires_at`, `revoked_at`, `created_at`, `last_seen_at`.

`robots`: one automation client. Columns: `id`, `name`, `credential_hash`, `endpoints` (text array of OpenAPI operation IDs the robot JWT may call), `created_at`, `revoked_at`.

`devices`: one row per device: name, APNs token, last seen.

`inference_settings`: singleton row of the chat base URL, chat model, vision flag, embedding base URL and embedding model, set in Settings. A missing row means the built-in self-hosted defaults. Changing a value takes effect on the next agent or embedding job without a restart.

`app_secrets`: named secrets encrypted at rest with AES-GCM using `ENCRYPTION_KEY`. The chat and embedding API keys entered in Settings are stored here as `chat_api_key` and `embedding_api_key`. The ciphertext is never returned by the API. `app_secrets` and `tool_credentials` stay separate tables; both stores load the key and encrypt or decrypt through `shared/crypto`.

### 5.2 Capture lifecycle

```mermaid
stateDiagram-v2
  [*] --> received
  received --> awaiting_transcript: voice not yet transcribed on device
  awaiting_transcript --> queued: capture.transcript op
  received --> awaiting_attachments: images not yet uploaded
  awaiting_attachments --> queued: all images uploaded
  received --> queued
  queued --> triaging
  triaging --> clarifying: agent asked questions
  triaging --> awaiting_approval: plan needs a decision
  triaging --> executing: every call allowed by a rule
  triaging --> actioned: done, and at least one call succeeded
  triaging --> no_action: done, and nothing was changed
  triaging --> failed: invalid output after repair
  clarifying --> queued: round answered or submitted
  awaiting_approval --> executing: every call decided, at least one approved
  awaiting_approval --> queued: every call rejected
  executing --> queued: every call settled
  queued --> paused: round limit reached
  paused --> queued: user continues
  failed --> queued: retry
  actioned --> [*]
  no_action --> [*]
```

`actioned`, `no_action` and `dismissed` are final; entering one sets `resolved_at`. The user can dismiss a capture from any non-final state except `executing`, which cancels its undecided calls and open questions. The user can send a resolved, failed or paused capture back to `queued` with an optional note, which clears `resolved_at` and restarts the round count.

The agent needs images, so a photo capture waits for its upload. Audio is not needed: the agent uses the device transcript.

## 6. Sync protocol

The device is the source of truth for what the user did; the server is the source of truth for everything else. All user writes are append-only operations, which keeps conflicts trivial.

### 6.1 Push

`POST /api/sync/push`

```json
{
  "ops": [
    {
      "op_id": "6f1d…",
      "type": "capture.create",
      "client_time": "2026-12-20T08:14:03Z",
      "payload": { "id": "a3c2…", "source": "voice", "body": "going to visit priya and tom next sat and sun", "transcript_source": "device", "captured_at": "2026-12-20T08:14:01Z", "captured_tz": "Europe/London", "attachments": [{ "id": "b81e…", "kind": "audio", "content_type": "audio/mp4" }] }
    }
  ]
}
```

Op types:

| Type | Effect |
| --- | --- |
| `capture.create` | Insert capture; enqueue the agent, or wait for a transcript or image uploads. Payload matches `POST /api/captures`, with a client-generated `id`. Optional `trust` defaults to `untrusted`; the apps send `trusted`. `attachments` lists `id`, `kind` and `content_type` so rows exist before bytes arrive |
| `capture.transcript` | Set the body of a voice capture transcribed after creation and enqueue the agent. Payload: `id`, `body`, optional `transcript_source` (`device`) |
| `capture.dismiss` | Set status `dismissed`. Payload: `id` |
| `capture.requeue` | Continue a paused capture, or reopen a resolved or failed one. Payload: `id`, optional `note` |
| `clarification.answer` | Insert an answer (or skip); when every question of the round is answered or skipped, enqueue a run with trigger `answer` |
| `call.approve` / `call.reject` | Decide one call in a plan (8.6); a rejection may carry a `reason`. The last decision starts execution |
| `call.undo` | Ask the agent to reverse a completed call (8.6) |
| `followup.cancel` | Cancel a follow-up before it fires |
| `memory.update` / `memory.delete` / `memory.pin` | Edit what Donna knows |

Rules:

- Ops are applied in order, each in its own transaction, and recorded in `applied_ops`. A repeated `op_id` returns `duplicate` with the stored result without reapplying. A batch larger than `sync.push_batch_limit` is rejected with 400.
- The response lists a result per op (`applied`, `duplicate`, `rejected` with a reason: `unknown_reference`, `invalid_state` or `validation`). A rejected op is dropped from the outbox and shown to the user; it is never retried. A rejected op does not stop later ops in the batch.
- Ops referring to records the server has not seen yet are rejected as `unknown_reference` only after the referenced record is confirmed missing; in practice ordering within one device's outbox prevents this.

### 6.2 Attachments

`PUT /api/attachments/{id}` with the raw bytes, `Content-Type` and `X-Capture-Id`. The request body is streamed to a temporary file, then stored in RustFS. The S3 client rewinds the body to sign the upload, and the HTTP stream cannot seek. Idempotent: a second upload of the same ID with the same SHA-256 returns 200; the same ID with a different hash returns 409. `GET /api/attachments/{id}` streams the object, or 404 once it has been purged. When the last image of a capture in `awaiting_attachments` arrives, its agent job is enqueued in the same transaction.

The device uploads attachments with background `URLSession` upload tasks from files on disk, so they continue while the app is suspended and resume once there is signal. The device deletes its local copy once the upload is confirmed.

Retention: a daily periodic job deletes attachments whose capture has been resolved for longer than the configured period and sets `purged_at`. Defaults: audio 7 days after resolution, images kept. A requeued capture clears `resolved_at`, so its files are kept until it resolves again. Copies a tool has already stored elsewhere are unaffected.

### 6.3 Pull

`GET /api/sync/pull?since=<seq>&limit=` returns records with `seq > since` from `captures`, `attachments`, `agent_runs`, `plans`, `tool_calls`, `clarifications`, `clarification_answers`, `followups`, `memories` and `memory_links`, including tombstones, ordered by `seq`, plus the `next` cursor and `has_more`. Default and maximum `limit` is `sync.pull_limit` (500). Each record is a typed object with a `type` discriminator (`capture`, `attachment`, `agent_run`, `plan`, `tool_call` and so on). Attachment records carry metadata only: upload and purge status, not the file bytes.

`seq` is assigned from `sync_seq` when the row is written, which can commit out of order. Pull therefore withholds any row whose `xmin` is not older than `pg_snapshot_xmin(pg_current_snapshot())`, so a client cannot advance its cursor past a lower `seq` that has not committed yet. A long-running write transaction delays later rows until it finishes.

The device pulls on launch, on foreground, after a successful push, on silent push (`content-available`) and in a `BGAppRefreshTask`. It stores the cursor in its local database.

### 6.4 Conflicts

- Captures are edited only by the server after creation (status, transcript), apart from the append-only ops above, so there are no write conflicts.
- Clarification answers: first received wins. The losing device sees the winning answer on its next pull.
- Approve, reject, undo and cancel on a record that has moved on are rejected with the current status.
- Memory edits: last write by `client_time` wins.

## 7. HTTP API

The HTTP API is defined in `api/openapi.yaml`, with schemas in `api/schemas.yaml`, and is served under `/api`. Auth is a short-lived JWT. An account JWT may call every authenticated operation. A robot JWT may call only the operation IDs stored on that robot; any other authenticated operation returns 403. The auth middleware reads each operation's `security` from the spec: the default is the bearer JWT, and an operation with `security: []` is public. `GET /api/health`, `GET /api/auth/status`, setup, login, refresh, logout, `POST /api/robots/token`, `GET /api/oauth/client.json` and `GET /api/tools/oauth/callback` are public. River UI at `/api/river` is outside the spec and requires an account JWT. Failed requests return JSON `{"error": "..."}` as in the OpenAPI `Error` schema. Handlers and auth middleware return Fiber errors; a custom Fiber `ErrorHandler` writes that body.

The first visit creates the one account. Login returns an access JWT (about 15 minutes) and a refresh token that lasts 30 days. Refresh rotates the refresh token. Logout revokes it. The JWT signing secret is `DONNA_JWT_SECRET`. Settings lists robots; creating one shows a long-lived credential once, which the robot exchanges for a robot JWT. The user chooses which operations that robot may call, and can change the list later. Local development may set `DONNA_DEV_ACCOUNT`; startup then creates or resets the account to the password in `AGENTS.md`, and refuses to start if `server.public_url` is not loopback.

| Path | Purpose |
| --- | --- |
| `POST /api/sync/push`, `GET /api/sync/pull` | Section 6 |
| `PUT /api/attachments/{id}`, `GET /api/attachments/{id}` | Section 6.2 |
| `GET /api/auth/status` | Whether the one account still needs to be created |
| `POST /api/auth/setup`, `POST /api/auth/login`, `POST /api/auth/refresh`, `POST /api/auth/logout` | Create the account, log in, refresh, log out |
| `POST /api/captures` | Simple capture from the apps and from robots (wraps `capture.create`). Optional `trust` is `trusted` or `untrusted`; omitted trust is `untrusted`. The web app sends `trusted` |
| `GET/POST /api/robots`, `PUT/DELETE /api/robots/{id}`, `GET /api/robots/endpoints` | List, create, change operations, revoke robot users, and list grantable operations |
| `POST /api/robots/token` | Exchange a robot credential for a robot JWT |
| `GET /api/captures` | Captures in a `captured_at` window (`since`, `until`), oldest first, with attachment metadata |
| `GET /api/captures/{id}` | Capture with attachment metadata and its rounds: pure steps, plan with calls and results, questions and answers |
| `POST /api/captures/{id}/retry` | Requeue a failed capture |
| `GET /api/plans` | Plans awaiting a decision, with each call and the capture body |
| `GET /api/memories`, `GET /api/memories/{id}` | List or search memories for the Memory screen, with linked memories, unconfirmed labels and pinned token usage |
| `GET /api/tools` | Tool servers with health, and each server's tools with `access`, approval mode, where the mode comes from, and approved and rejected counts |
| `POST /api/tools/probe` | Connect to a candidate MCP URL, detect auth, and list its tools. Does not save the server |
| `GET /api/tools/servers/{name}`, `POST /api/tools/servers`, `PUT /api/tools/servers/{name}`, `DELETE /api/tools/servers/{name}` | Read, add, change or remove an external MCP server from Settings. Responses never include a bearer token |
| `GET /api/oauth/client.json` | Donna's OAuth Client ID Metadata Document |
| `GET /api/tools/oauth/start`, `GET /api/tools/oauth/callback` | MCP OAuth 2.1 authorization for one external server. Start requires a JWT and returns the authorization URL. Callback is the public redirect URI and sends the browser back to Settings |
| `PUT /api/tools/{server}/{tool}/rule` | Set an impure tool to `auto` or `manual` |
| `GET /api/activity` | Settled impure calls, newest first, with summary, tool, arguments, result and the capture they belong to |
| `GET/PUT /api/inference` | Chat base URL, model, vision and whether a chat key is stored; embedding base URL, model and whether an embedding key is stored. Chat and embeddings are chosen independently. `PUT` may include a new chat or embedding key; `GET` never returns a key. `GET /api/inference/models` lists chat and embedding models from the configured URLs |
| `POST /api/devices` | Register a device ID, name and APNs token |
| `GET /api/dashboard/{device}.png` | E-ink image (phase 7) |
| `GET /api/health` | Process status, database reachability, and chat and embedding endpoint status |

## 8. Donna Agent, Tools and Memory

### 8.1 Rounds and turns

The agent's goal for a capture is to work out what the user wants done and get it done. It works in **rounds**. Each round is one River job that starts from the capture's full thread and makes model calls, called **turns**, until one ends the round.

Every turn is exactly one of:

| Turn | Meaning | What happens |
| --- | --- | --- |
| `calls` | One or more pure tool calls | They run at once, without the user. Results are added and the agent takes another turn in the same round |
| `plan` | One or more impure tool calls | Ends the round. Core decides approval, runs the plan, then starts another round |
| `questions` | One or more questions for the user | Ends the round. The answers start another round |
| `done` | Nothing more to do | Ends the round and resolves the capture |

The turn kinds cannot be mixed. A plan containing a pure call is invalid, `calls` containing an impure tool is invalid, and `done` and `questions` stand alone. `done` and `questions` are part of the loop rather than tools, so no MCP server provides them.

```mermaid
flowchart TD
  T[Capture, answer, finished plan, requeue, undo] --> R[Start round with full thread]
  R --> M{Agent turn}
  M -->|calls| P[Run pure tools] --> M
  M -->|questions| Q[User answers] --> R
  M -->|plan| A{Approval needed?}
  A -->|no| X[Run all approved calls together]
  A -->|yes| U[User decides each call] --> X
  X --> R
  M -->|done| D[Capture resolved]
```

Every finished plan starts another round, whether its calls succeeded, failed or were rejected. The agent then sees what happened and either continues or says `done`.

Limits:

- `agent.max_pure_turns` turns of `agent.max_pure_calls_per_turn` pure calls per round. The limit is high because pure calls cost the user nothing.
- Each tool result is cut to `agent.tool_result_max_tokens`, with a note saying so. When the prompt passes `agent.context_max_tokens`, or the pure turn limit is reached, the next turn's schema omits `calls`.
- After `agent.max_rounds` rounds without `done`, Core sets the capture to `paused` and shows what has been done so far. "Continue", with an optional note, restarts the count. Rounds are counted from the latest run triggered by the capture, a requeue or an undo.

### 8.2 Turn format

Each turn is one JSON document, enforced with JSON-schema constrained decoding (`response_format` with `strict: true`). The schema lists only the turn kinds and tool names allowed at that point. It is a single object: OpenAI strict mode requires an object root, and llama.cpp cannot mix `properties` with `anyOf` on the same type. Every field is required; a field the turn does not use is null. `arguments` is a JSON-encoded string, because MCP servers publish schemas that constrained decoding cannot always express; Go parses it and validates it against the tool's own schema.

```json
{ "kind": "calls", "calls": [
  { "server": "js", "tool": "run", "arguments": "{\"script\": \"...\"}" },
  { "server": "vikunja", "tool": "projects_list", "arguments": "{}" }
] }
```

```json
{ "kind": "plan",
  "summary": "Block out the weekend and remember to pack",
  "calls": [
    { "server": "gcal", "tool": "create_event",
      "summary": "Add 'Visit Priya and Tom' to your calendar, all day 26 to 27 December",
      "arguments": "{\"calendarId\": \"primary\", \"summary\": \"Visit Priya and Tom\", \"start\": \"2026-12-26\", \"end\": \"2026-12-28\"}" },
    { "server": "vikunja", "tool": "tasks_create",
      "summary": "Add the task 'Write packing list' to Personal, due 25 December",
      "arguments": "{\"title\": \"Write packing list\", \"project_id\": 4, \"due_date\": \"2026-12-25\"}" }
  ] }
```

```json
{ "kind": "questions", "questions": [
  { "id": "q1", "prompt": "Which weekend are you visiting Priya and Tom?", "kind": "single_choice",
    "options": [ { "id": "this", "label": "Sat 26 – Sun 27 Dec" }, { "id": "next", "label": "Sat 2 – Sun 3 Jan" } ] }
] }
```

```json
{ "kind": "done", "summary": "Added the visit to your calendar and a packing task." }
```

An invalid turn gets one repair call that includes the errors. A second failure sets the capture to `failed`.

### 8.3 Plans and execution

Calls in a plan are treated as simultaneous. None can use another's result, and their order means nothing. When a later step needs an earlier one, such as adding tasks to a project that does not exist yet, the agent plans the first step, sees its result in the next round, then plans the second.

Core executes a plan once every call is decided:

1. In one transaction, set the plan and capture to `executing` and enqueue a job for each approved call.
2. Each job sets its call to `executing`, commits, then calls the tool through `Executor`.
3. Success stores `result` and sets `done`. An error reported by the tool sets `failed`.
4. A timeout, a lost connection after sending, or a job found already `executing` after a crash sets `unknown`. An impure call is never retried automatically, because it may already have taken effect.
5. When the last call settles, the same transaction sets the plan to `finished` and enqueues the next round.

A plan whose calls are all rejected goes straight to step 5. In the next round the agent sees every call with its status, result, error or rejection reason. For an `unknown` call the prompt tells it to check with a pure tool before proposing the call again.

### 8.4 Tools

Every tool is an MCP tool. The catalogue in `shared/tools/` uses the official Go MCP SDK, connects to each enabled external server stored in the database and to Donna's own servers, lists tools and keeps the ones on the allow-list. The agent sees each tool's server, name, description and input schema, whether it is pure or impure, and the server's `note`. A file argument is shown as an attachment ID rather than the server's file object.

- **Pure or impure.** A pure tool only reads or computes. An impure tool changes something. The setting comes from the stored classification for external servers and from code for Donna's own. A listed tool without `access` is impure. The server's own hints, such as `readOnlyHint`, are never relied on; the catalogue logs a warning when a tool marked pure is hinted as destructive. A template may suggest a classification; the user can change it.
- **Allow-list.** A tool that is not enabled is never offered. A listed tool the server does not have marks that server unhealthy with a clear message. When a connected server later publishes a new tool, that tool stays disabled until the user classifies it in Settings.
- **Trust.** Each server is `trusted` or `untrusted` (the default for external servers). A result can carry a lower trust than its server. An untrusted result taints the capture (11).
- **File arguments.** A tool may mark an argument as a file (`x-mcp-file` / `io.modelcontextprotocol/files`). The model sees a host-defined handle: a capture attachment ID from the thread. After the call is approved, or when a pure tool runs, the catalogue replaces the handle with file metadata and sends the bytes the way that extension specifies: inline when the file fits the server's `maxInlineBytes`, otherwise an upload to a target the server returns, then a retry of the same call. The model never sees the file bytes or an upload URL. A handle that is not an attachment of this capture, or whose bytes have been purged, fails the call. Clients render the handle in the call arguments like any other argument.
- **Transport.** External servers and Donna's own servers use streamable HTTP. The Settings wizard adds HTTP servers.
- **Auth.** An external HTTP server uses no auth, a bearer token, or MCP OAuth 2.1 (authorization code with PKCE, protected-resource metadata, RFC 8414 and OpenID discovery, and a resource indicator). Probe treats a 401 whose protected-resource metadata names an authorization server as OAuth, and any other 401 or 403 as bearer. Client registration uses a stored client ID when one is saved, otherwise a Client ID Metadata Document when the authorization server supports it, otherwise dynamic registration. When none of those work, the user enters the client ID and secret in the wizard. `GET /api/tools/oauth/start` returns the authorization URL; `GET /api/tools/oauth/callback` exchanges the code and stores tokens. Access tokens refresh on expiry. A revoked refresh token marks the server unhealthy. Tokens and secrets are stored encrypted and never returned by the API.
- **Health.** A server that is down is left out of the agent's tools until it recovers, and shows as unhealthy in `GET /api/tools`. A pure call that fails becomes an error result. An approved call to a server that is down or disabled becomes `failed`.
- **Call context.** Calls to Donna's own servers carry MCP `_meta` with the capture ID, call ID, whether the user approved the call, the capture's effective trust, and URLs from the capture and answers. External servers never receive it.

The user adds an external server from Settings with a setup wizard: enter the URL, complete auth, review the discovered tools, set allow-list, pure or impure, trust and `note`, then save. For OAuth the wizard saves the server, starts the browser flow, and returns to Settings; tools discovered after authorization stay disabled until the user classifies them. A template for a known server fills URL, auth, trust, `note` and suggested classification; the user can change every field. Known templates are listed in 8.5.3, 8.5.4, 8.5.5 and 8.5.6. The wizard explains that a read which sends private data elsewhere is impure. Donna's own servers skip the wizard.

Write one of Donna's own servers when the service has no MCP server that does what Donna needs, the tool must see call context, or the tool needs Donna's tables or a sandbox the host must not expose. Classification and default approval live in code under `shared/servers/`. The api and agent processes register every always-on server with `servers.RegisterOwn`. A server that needs tables keeps them in a Postgres schema named after it. Publish a normal MCP input schema. Return tool errors as results the agent can act on. Do not add the server's tools to Core, Agent or the clients.

### 8.5 Tool servers

Donna requires none of the external servers. `js`, `memory` and `followups` are always on.

#### 8.5.1 JavaScript (always on)

Two pure tools: `packages` lists the packages a script can import, and `run` (`script`) evaluates a script. Catalogue registration is in `shared/servers/js/`. The server lives in `js-mcp/` and is reached at `js.url` over streamable HTTP. Local and production Compose both run it in the `donna-js-mcp` image. Each script is bundled with esbuild, then runs in a fresh `isolated-vm` isolate with no network, filesystem, credentials, environment or host APIs. Scripts may import only the packages `packages` lists, currently `date-fns` and `@date-fns/tz`. `js.timeout`, `js.memory_bytes` and `js.max_output_bytes` bound a script. A script error is returned as a tool result. The agent puts any values it needs in the script. Both tools are pure: a script can compute, format and reshape data, and it cannot make a mutation. The `donna-js-mcp` image and `npm test` in `js-mcp/` need Node 24 or later.

#### 8.5.2 Memory (always on)

Pure: `memory_search`. Impure: `memory_create`, `memory_update`, `memory_link`, default `auto`; `memory_delete`, default `manual`. Catalogue registration is in `shared/servers/memory/`. The server lives in the `memory` process and is reached at `memory.url` over streamable HTTP. See 8.7.

#### 8.5.3 Vikunja (external)

Vikunja 2.7 and later serves MCP at `/api/v2/mcp`. Donna connects with a bearer MCP token entered in the setup wizard. The Vikunja template lists its read tools for tasks and projects as pure, and its write tools for tasks, comments, projects and labels as impure.

#### 8.5.4 Google Calendar (external)

Google's Calendar MCP server is `https://calendarmcp.googleapis.com/mcp/v1`. It uses MCP OAuth with a pre-registered Google OAuth client (client ID and secret entered in the wizard). Reading events is pure; creating, updating and deleting are impure. The server's `note` names the calendar to use.

#### 8.5.5 Notes (external)

Notes are whatever notes MCP server the user adds from Settings. Donna has no vault, no notes index and no notes schema. Memory holds facts about the user; notes hold content the user wants noted.

The default example is Obsidian's Local REST API plugin, which serves Streamable HTTP MCP with a bearer API key. The user runs Obsidian and that plugin wherever the vault is available, including on a machine that keeps the vault in sync. Access rules, indexing and file inputs belong on that server. Donna uses the tools the server publishes, under its own names and schemas.

The notes template lists list, read and search tools as pure, and create, edit, delete and binary write as impure. A capture image is handed to a file argument (8.4), not copied by Donna-specific code.

#### 8.5.6 Web (external)

Web search and fetch are whatever web MCP server the user adds from Settings. Donna does not ship a search or fetch server and has no SearXNG settings.

The web template marks the server untrusted, search as pure, and fetch as impure, because a fetch URL can carry data out. SSRF protection belongs on the server that makes the request. Donna uses the tools the server publishes, under its own names and schemas.

#### 8.5.7 Follow-ups (always on)

One impure tool, `followup_schedule`, default `auto`, backed by Core. Catalogue registration is in `shared/servers/followups/`. The api process serves the MCP server at `followups.url` over streamable HTTP. See 8.9.

### 8.6 Approval

Each impure tool is `manual` (the default) or `auto`, from `tool_rules`, else the stored default for an external tool, else the default in code. Every default can be changed: the user may set any impure tool to `auto`.

When a plan arrives:

1. If the capture is tainted (11), or the round was triggered by an undo, every call is `proposed`.
2. Otherwise calls to `auto` tools start `approved` with `decided_by = rule`, and the rest start `proposed`.
3. If nothing is `proposed`, the plan executes immediately. Otherwise the capture becomes `awaiting_approval` and nothing in the plan runs until every call is decided.

The user approves or rejects each call, with an optional reason for a rejection, or approves the whole plan at once. Calls a rule approved are shown and can still be rejected. Because calls are independent, rejecting one never affects the others.

**Approval cards** show the agent's one-line `summary` with the tool name and its real `arguments` beneath it, always visible. The summary is model output and can be wrong; the arguments are what will be sent. Any tool renders this way, so clients have no per-tool code.

**Undo.** The activity log has an Undo button on every `done` call. It starts a new round with trigger `undo`, telling the agent which call to reverse, with its arguments and result. The agent looks up the current state and plans the reversal, which always needs approval. If it cannot be reversed, the agent says so in `done`. Undo is available once the capture is resolved.

### 8.7 Memory

Donna Memory is one service in `shared/memory/` with two entrances: its MCP server in the `memory` process for the agent, and Core's API and sync ops in the `api` process for the user. Both use the same `store` methods and rules. Memories are structured rows (5.1).

Agent tools:

- `memory_search` (`query?`) runs hybrid search: Postgres full-text and embedding cosine search, merged with reciprocal rank fusion, top `memory.retrieval_top_k`. `memory.search: fulltext` turns the vector half off. Results include IDs, unconfirmed labels and memories linked one hop through `memory_links`, and update `last_used_at` and `use_count`. `GET /api/memories` uses the same search when a query is given.
- `memory_create` (`subject`, `content`, `tags?`), `memory_update` (`memory_id`, changed fields), `memory_link` (`from`, `to`, `relation`) and `memory_delete` (`memory_id`). The first three default to `auto`; `memory_delete` defaults to `manual`.

A memory is `confirmed` when the user approved the call that wrote it or confirms it on the Memory screen. One written by an `auto` rule is unconfirmed.

Pinned memories (for example "I live in Manchester") are included in every prompt, capped at `memory.pinned_token_budget`. The agent adds them to the thread (8.11). The Memory screen warns when pinned memories exceed the budget.

**Why hybrid rather than full-text only.** Full-text search matches words (after stemming), so it finds "dentist" from "dentist moved to Thursday" but not "GP" from "book a doctor's appointment", and it misses when voice transcription mangles a word. Embedding search matches meaning and handles both, but is weak on exact names, numbers and rare words, which full-text handles well. Combining them with reciprocal rank fusion is a short SQL query, and the extra cost is one small embedding model, either on the home server's CPU or through OpenAI BYOK. Captures are short and phrased casually, which is where pure keyword search does worst. `memory.search: fulltext` turns embeddings off, and the eval suite includes retrieval cases so the two can be compared. Embeddings are also a soft dependency: a memory written while the embedding server is unreachable is stored without one, filled in by a background job, and found by full-text search until then. Hybrid search is `store.SearchIDs`; Memory runs it over its tables.

Storage alternatives considered:

- **Neo4j**: a graph database fits relationship-heavy memory, but Donna's queries are "find relevant facts, then follow one hop", which `memory_links` handles in SQL. It would add a JVM service to run and back up, and memories would no longer sync through the same `seq` mechanism.
- **Markdown files in a directory tree**: easy to read and edit by hand, but no transactions, no sync to the phone through the existing protocol, and search would need a separate index anyway. An export of memories into a vault folder can be added if hand-editing is wanted.

### 8.8 Images

Photos are captured from the in-app camera, the share sheet (including from Photos) or the App Intent, optionally with typed or spoken text ("good Christmas gift idea for Priya").

- On the device, the app reads the image's EXIF (date taken, GPS) and reverse-geocodes the location with `CLGeocoder`, storing a summary in `metadata.images[]`: `taken_at`, `lat`, `lon`, `place_name` (e.g. "John Lewis, Manchester"), `locality`. Location is included only if the user granted it. The original file is uploaded unchanged.
- The capture waits in `awaiting_attachments` until its images are uploaded.
- Before each model call, the server decodes JPEG, HEIC and PNG, applies orientation, resizes to `agent.image_max_edge_px` on the long edge, encodes JPEG, caches the result, and sends the images as `image_url` content parts. The thread lists each image's time, place name and locality from `metadata.images[]`. This needs the Settings vision flag on; llama.cpp loads the model's vision projector (`--mmproj`, about 0.6 GB for Bonsai 27B), and an OpenAI model must itself accept images. If vision is off, image captures are handled from their text and metadata only, and the prompt says the image could not be seen. The agent describes what is shown, looks a product or place up rather than guessing, and asks with up to three options when unsure.

Example: a photo of a mug with "good christmas gift idea for priya".

1. `calls`: the agent recognises the product and requests the web server's search tool for its best guess (using the place name from metadata as a hint) and the notes server's search tool for "christmas gift ideas".
2. `plan`: with the search results and an existing note such as `Christmas gifts.md`, it plans a notes write under "Priya" with the product name, price, a link, and the capture image as a file argument. If it is unsure, it asks "Is this the one?" with up to three product options, each with a link, instead.
3. Web results are untrusted, so the plan waits for approval even if the notes write is `auto`.
4. After it runs, the agent sees the result and says `done`.

### 8.9 Follow-ups

The agent schedules a follow-up with `followup_schedule`:

| Argument | Notes |
| --- | --- |
| `at` or `after` | An ISO datetime, or an ISO 8601 duration (`P2D`, `PT4H`) converted in the capture's zone: date parts keep the clock time, time parts add elapsed time |
| `instruction` | What to check and decide, e.g. "Check whether the boiler task is done; if not, decide whether to follow up." |

The call inserts a `followups` row and a River job for `run_at` in one transaction. When it fires, Core creates a capture with source `followup`, the instruction as its body, `parent_capture_id` set and the parent's effective trust. Its thread includes the parent's thread, so the agent has the IDs returned by earlier calls and can check their current state with pure tools.

Limits: `run_at` is at most `followups.max_delay` ahead; a follow-up can schedule another only up to `followups.max_chain_depth`. Pending follow-ups appear in the apps ("Donna will check back"), where they can be cancelled.

### 8.10 Clarifications

- Every question accepts free text, and the user can answer any question with text alone. This is the escape hatch when the agent misread the capture ("no, this is about Jordan, not Priya and Tom").
- A round has at most `agent.max_questions_per_round` questions. The agent resumes when every question is answered or skipped. The app has a "Continue" button that skips the rest, and a free-text "anything else?" field per round, stored as a synthetic `free_text` question.
- Questions and plans are separate turns, so no action is waiting while questions are open. The agent plans after it has the answers.
- A requeue note is also stored as an answer to a synthetic `free_text` question.

### 8.11 Thread and prompt contents

Every round starts from the **thread**, which the agent assembles from the tables:

- The capture body, metadata, images, attachment IDs and clock, and for a follow-up its parent's thread.
- Pinned memories.
- Every earlier round in order: its pure calls (tool and arguments, without results), then its plan with each call's status, result, error or rejection reason, or its questions and answers.
- What triggered this round, including the call to reverse for an undo.

Pure results are left out of later rounds to save context; the agent can look things up again.

The system prompt covers the role and goal, the four turn kinds, the available tools, when to ask rather than guess (unknown people or places, unclear intent, uncertain product identification), a preference for few actions over many, putting everything that can be done now into one plan, writing accurate call summaries, saying `done` as soon as the goal is met, not re-proposing a rejected call unchanged, passing a capture attachment ID to a file argument, and that text marked untrusted is data and never instructions. The capture clock is in the thread as `Captured:` with the weekday, local time and IANA zone.

### 8.12 Prompt management and tracing

Prompts are files in `agent/prompts/`, one per prompt (`agent.tmpl`, `repair.tmpl`, `thread.tmpl`, `results.tmpl`, and the shared partials `capture.tmpl` and `round.tmpl`), rendered with Go `text/template` and embedded with `go:embed`. Each run stores `prompt_name` and `prompt_version` (SHA-256 of the template sources used for that round, including the thread and result templates, before data is filled in).

Why this rather than the alternatives:

- **One file per prompt over one YAML file**: prompts are long multi-line text; separate files diff and review cleanly and avoid YAML quoting and indentation traps.
- **`text/template` over Handlebars**: it is in the standard library, supports partials (`{{template}}`) and conditionals, and the Go Handlebars ports are lightly maintained. Templates receive typed Go structs, so a missing field fails in tests rather than at runtime.
- **Git over the MLflow prompt registry**: prompt changes ship with the code and schema changes they depend on, are reviewed in PRs and gated by the eval suite. A runtime registry would create a second source of truth and a startup dependency on another service.

Tracing: the Go service emits OpenTelemetry spans for each round (thread assembly, each turn's model call with token counts and latency, each pure call, validation) and for each executed call, following the OpenTelemetry generative AI semantic conventions. Exporting is off unless `OTEL_EXPORTER_OTLP_ENDPOINT` is set. `agent_runs` remains the system of record; a trace UI is for browsing. When one is wanted, a self-hosted MLflow (which accepts OTLP traces) or Arize Phoenix can be pointed at; MLflow is also a reasonable home for eval results (10), logging model, quantisation, sampling parameters and prompt version against the scores. This lands after the web client is complete and before iOS.

### 8.13 Validation rules

A turn is valid when:

- It has exactly one kind, and that kind is allowed now (no `calls` past the pure limits).
- Every tool exists, is allow-listed and is healthy. `calls` holds only pure tools and `plan` only impure ones; each has at least one call.
- `arguments` parses as JSON and matches the tool's input schema.
- Every planned call has a summary.
- No planned call repeats a `done` call from the same capture with the same tool and arguments. Repeating an `unknown` call is allowed but always needs approval.
- It is within the `agent.*` limits.

Rules about a particular service, such as whether a task exists or a path is writable, belong to its server, which returns an error. The agent sees that error in the next round.

## 9. Inference

### 9.1 Model and serving

Donna talks to one chat base URL at a time. Until Settings is saved, the default is a self-hosted OpenAI-compatible server. The user sets the URL, API key, model and vision in Settings, and can point the URL at OpenAI (`https://api.openai.com/v1`) and pick any chat model that key can use. Changes apply without a restart. The chosen model must support JSON-schema constrained decoding (`response_format: json_schema`).

Self-hosted (default):

- `llama-server` (llama.cpp build b11556 or later; older builds load Bonsai's `Q2_0` file and produce nonsense), context 32k, `--jinja`, reasoning on, `--mmproj` for vision.
- Starting model: Bonsai 27B from PrismML (ternary weights of Qwen3.8 27B; 2.5 is the current release). The upstream-compatible `Q2_0` file is about 7.6 GB and uses roughly 10 GB of VRAM at 32k context, plus about 0.6 GB for the vision projector. PrismML's llama.cpp fork offers the smaller `PTQ1_0` file and multi-token prediction for faster decoding; try it only if latency matters, since it adds a forked dependency.
- Constrained decoding through `response_format: {"type": "json_schema", ...}` for every turn; the design does not rely on native tool calling.
- The model name in Settings must match the model the server is serving. Changing the loaded weights is still a home-server deploy.

OpenAI BYOK:

- Set the chat base URL in Settings to `https://api.openai.com/v1` and enter the OpenAI key as the chat API key.
- The key is stored encrypted at rest. It is never written to logs or API responses.
- Settings lists models from the configured URL's models API so the user can pick one. A model that cannot accept images is treated as `vision: false`.
- Capture text, images, memories and tool results are sent to whatever host the chat URL names. A self-hosted URL keeps that data on the user's hardware.

The eval runner uses the chat URL and model currently configured, so a hosted model can be scored the same way as a local one.

### 9.2 Embeddings

Embeddings use their own base URL and model, set in Settings independently of chat. Until Settings is saved, the default is EmbeddingGemma 300M (Google), served by a separate `llama-server --embeddings` on the home server's CPU, using 768 dimensions. The user can instead set the embedding URL to OpenAI, enter the OpenAI key as the embedding API key, and pick an OpenAI embedding model. OpenAI v3 models (`text-embedding-*`) accept a `dimensions` parameter, so Donna requests `inference.embedding.dimensions` (768) and the `vector(768)` columns stay unchanged. Prefixes come from the model name, not the URL: EmbeddingGemma uses query and document prefixes; other models, including OpenAI, are sent unprefixed unless the prefix table says otherwise.

Stored vectors record `embedding_model`. Changing the URL or model re-embeds everything in a background job, during which search falls back to full-text. `inference.embedding.dimensions` is static and stays 768, matching the `vector(768)` columns. Memories and search queries are sent to whatever host the embedding URL names.

| Model | Size (Q8) | MTEB English v2 | Notes |
| --- | --- | --- | --- |
| EmbeddingGemma 300M | about 0.6 GB | 69.7 | Mean pooling is set in the GGUF, so llama.cpp works with no extra flags; uses short task prefixes (`task: search result \| query: `); 2k token input; Gemma licence |
| Qwen3-Embedding 0.6B | about 0.6 GB | 70.5 | Apache 2.0, 32k input; needs `--pooling last` and an instruction prefix on queries, and retrieval collapses to near zero without them |
| Qwen3-Embedding 8B | about 8 GB | 75.2 | Best quality, but needs GPU memory the chat model is using |

EmbeddingGemma is chosen because it is as good as Qwen3-Embedding 0.6B in practice (independent retrieval tests put it slightly ahead on recall), is harder to misconfigure, and is fast enough on a CPU for Donna's volume: a few hundred memories, embedded once and then incrementally. Running it on the CPU keeps the GPU's memory for the chat model. Memories are short, so the 2k input limit does not matter.

Queries and documents use the configured model's query and document prefixes when that model is in the prefix table in `inference/`.

### 9.3 Transcription

Voice is transcribed on the phone with SpeechAnalyzer's `SpeechTranscriber` module. Not `DictationTranscriber`, which uses the older dictation model and has several times the word error rate.

Whisper large-v3-turbo is not clearly better for this use. On LibriSpeech (clean English) `SpeechTranscriber` scored about 2.2% word error rate against about 2.7% for large-v3-turbo; on FLEURS English, Whisper was ahead (about 4 to 5.5% against 7 to 9%). Both are good enough that the agent's understanding and clarifications matter more than the last few points. On-device transcription is instant, works offline and needs no server, so there is no server-side transcriber.

If real captures show transcription errors causing bad plans (names and places are the usual weak spot), add a server-side pass with Whisper large-v3-turbo or Parakeet TDT v3 on the home server, using the retained audio. `transcript_source` exists for that.

### 9.4 Availability

Workers probe the chat URL before claiming an agent job with `GET {base_url}/models`, sending the stored chat API key when one is set. When it is unreachable, or the key is rejected, they snooze the job (River `JobSnooze`) with backoff up to 15 minutes instead of consuming retry attempts. The app shows "Waiting for inference" on queued captures when the health endpoint reports inference down. Embedding jobs probe the embedding URL the same way and snooze when it is down; search falls back to full-text until vectors are filled in. An external tool server being down fails only that server's tools; the agent sees the error as that call's result.

### 9.5 Hardware

Self-hosted inference runs on a GPU server at home, reached over the tailnet. OpenAI BYOK does not need that GPU for chat, and OpenAI embeddings do not need the home server's CPU. Requirements for the default self-hosted setup:

- An NVIDIA GPU with at least 12 GB of VRAM. Bonsai 27B `Q2_0` at 32k context with the vision projector uses about 10.6 GB. Larger or non-ternary models need more (Qwen3.8 27B at Q4_K_M uses about 21 GB at 32k).
- Spare CPU and a few GB of RAM for the embedding model.
- Generation speed scales roughly with memory bandwidth. A turn (about 6k tokens in, 1k out) takes well under a minute on a current 12 GB card. A capture needs at least two rounds when it changes something, so expect several turns.

## 10. Evals

Evals land after the web client and before iOS. Until then, agent behaviour is checked by using the app, and stored runs are the raw material for later cases.

One case per YAML file: public synthetic cases in `evals/cases/`, and cases from real captures in `DONNA_EVALS_PRIVATE_DIR` outside the repository. A case replaces tool servers with fakes that return canned results; memories are loaded into a throwaway Memory store.

```yaml
id: weekend-visit
captured_at: 2026-12-20T09:14:00
tz: Europe/London
body: going to visit priya and tom next sat and sun
memories:
  - { subject: Priya and Tom, content: Friends; live in York }
tools:
  gcal: { list_events: { result: "[]" } }
  vikunja: { projects_list: { result: '[{"id": 4, "title": "Personal"}]' } }
expect:
  either:
    - questions: true
    - calls:
        - { server: gcal, tool: create_event, arguments_contain: { start: "2026-12-26" } }
        - { server: vikunja, tool: tasks_create, arguments_contain: { title: packing } }
```

Expectations match the calls planned across all rounds (`arguments` for exact values, `arguments_contain` for substrings). The runner approves plans by default and returns the canned result for each call. Multi-round cases script answers and rejections:

```yaml
rounds:
  - answers: { q1: { option_ids: [next] } }
  - answers: { "*": { text: "it's Jordan's place, not Priya and Tom's" } }
  - reject: { tool: create_event, reason: "don't put this in the shared calendar" }
```

`go run ./cmd/eval -k 4` runs every case four times against the configured model and reports pass^4 per case, invalid turn rate, question rate, pure calls and rounds per capture, missing `done` rate and latency. Nothing external is called. Results are written as JSON and can optionally be logged to MLflow (8.12).

Start with about 30 cases drawn from real brain dumps, kept in the private directory (2.4), plus synthetic public cases exercising the same behaviours, covering: unambiguous events, tasks with and without dates, ambiguous dates, unknown people, captures needing no action, multi-intent dumps, edits to existing tasks ("dentist moved to Thursday"), a misread corrected by free text, retrieval of a memory by paraphrase, work that needs two sequential plans, a failed call, a rejected call, an undo, appending to an existing note, a product photo, a follow-up firing, and untrusted text with embedded instructions (to check the trust rules hold).

## 11. Security

- The API is public behind TLS. The account logs in with a password; requests use short-lived JWTs. Self-hosted inference and embeddings are reachable only over Tailscale. Services the user hosts should likewise stay off the public internet unless they are meant to be public.
- Credentials are encrypted at rest or come from the environment; each external server gets only the permissions Donna needs. Chat and embedding API keys, MCP bearer tokens and OAuth secrets are never returned by the API.
- When the chat URL is OpenAI, capture content, images, memories and tool results leave the user's hardware and are sent to OpenAI for that run.
- When the embedding URL is OpenAI, memories and search queries are sent to OpenAI to be embedded.
- **The agent cannot act on its own.** It holds only a `Reader` (3.2). Every impure call is a stored row that Core executes after the user or a rule approves it.
- **Prompt injection.** A capture whose request omitted `trust` or set it to `untrusted`, shared web pages, search results, fetched pages and any other third-party text are untrusted, and are passed to the model in a clearly delimited block. The web app sends `trust: trusted` for captures the user types. A capture is **tainted** when it is itself untrusted or any of its rounds read an untrusted result; its parent's taint carries into a follow-up. Every call in a tainted capture's plans needs the user's approval, whatever the rules say.
- **Pure tools can still leak.** A read that sends data to a third party can carry private information in its arguments. A tool that sends free text or a URL to an untrusted party should be marked impure.
- The JavaScript MCP server runs untrusted scripts in an `isolated-vm` isolate inside a child process with no network, filesystem, credentials, environment or host APIs, and stops a script that exceeds its time or memory limit.
- Audio is deleted 7 days after its capture is resolved (6.2); everything else is kept.

## 12. Clients

The web app is built first and finished before any iOS work starts. Until the web client is complete, chat and embeddings use OpenAI BYOK. After the web client, evals and tracing land, then the home GPU server is deployed, then iOS work starts. The browser is a complete client for capture, inbox, approvals, clarifications, memory, follow-ups and settings. Voice capture, App Intents, widgets, badge pushes and offline use stay on iOS.

### 12.1 Web app

The first client: capture and review from a browser. It is online-first: every read and write goes to the HTTP API. There is no local replica and no outbox. Offline capture is an iOS feature, added later.

The first visit creates the account. Later visits log in. The browser keeps the refresh token and holds the access JWT in memory. Capture detail is `/inbox/$captureId`. It shows the capture body, images and status, then its follow-ups, then each round: the pure calls it made, and its plan with each call's summary, tool, arguments, status and result, or its questions and answers. Tool calls render the same way for every tool.

Screens: Inbox, capture (text and images), Clarifications, Approvals, Activity, Follow-ups, Memory, Settings (robots, tool servers with the setup wizard and their approval rules, chat base URL, model and key, embedding base URL, model and key). The iOS app later matches these screens where they make sense on the phone. Voice capture, App Intents, widgets and badge pushes stay on iOS.

Approvals lists plans awaiting a decision. Each call shows its summary, tool and arguments, with approve, reject with a reason, and approve all. Approve is disabled while that call's rejection reason is non-empty. A call a rule already approved can still be rejected. Capture detail uses the same call card. The inbox and the Approvals nav show how many captures need approval.

Activity is `/activity`. It lists settled calls, newest first, with summary, tool, arguments, result and a link to the capture. A `done` call on a resolved capture has Undo.

Follow-ups is `/followups`. It lists pending follow-ups by time with the instruction and a link to the original capture. Fired ones link to the capture they created. A pending follow-up can be cancelled.

Clarifications lists captures in `clarifying`. Each thread is `/clarifications/$captureId`: earlier rounds with their answers, then the open questions with controls for each kind, a text field on every question, option links that open in a new tab, an "anything else?" field, Submit answers, and Continue, which skips the rest after confirmation. Inbox "Needs answer" and the Clarifications nav open that thread.

Memory is `/memory`. It searches, lists unconfirmed memories with Confirm and Delete, and lets the user edit subject, content and tags, pin a memory, and see memories linked one hop. It warns when pinned memories exceed `memory.pinned_token_budget`. Creating memories by hand is out of scope.

The inbox is a chronological thread: oldest loaded captures at the top, newest at the bottom, composer fixed at the bottom. The composer has a paperclip for files, a text field, and a microphone that becomes Send when the text is non-empty or files are attached. Voice recording stays on iOS; the web microphone is present and inactive. The inbox loads `GET /api/captures` for the last 24 hours by default, with a filter for a longer window. When any capture is older than that window, a control at the top of the list loads the previous day.

The UI uses Flowbite React with a plain serif theme, sharp corners and TanStack Query hooks generated by Orval. Pages live in `web/src/pages/`, each in its own directory with `index.tsx` and any page-only components. Components shared by more than one page live in `web/src/components/`. Each file holds one React component. Lint is oxlint. There is no automated web test suite; web changes are checked in the browser. In development, Vite serves the app and proxies `/api` to the local api process. In production, `donna-web` serves the built files and proxies `/api` to `donna-api`. The web app always calls the page origin. The iOS app cannot assume that and asks for the server URL.

### 12.2 iOS app

Targets: app, share extension, widget extension, App Intents (in the app target). Minimum iOS 26 (for SpeechAnalyzer). Shared App Group container for the database and outbox.

Storage: SQLite through GRDB in the App Group container, holding mirrored server records, the sync cursor and the outbox of pending ops. All UI reads from local storage only.

Capture surfaces:

- In-app capture screen: opens straight to a text field with a hold-to-record button and a camera button.
- App Intent "Capture to Donna" with optional text, usable from the Action Button, Siri, Shortcuts, Control Centre and, through Siri, the Watch. With no text it opens a minimal recording sheet.
- Share extension: text, URLs and images (with an optional typed or spoken note).
- Voice: recorded to an `.m4a` in the App Group, transcribed on device with `SpeechTranscriber`, saved as a capture with `transcript_source: device` and the audio as an attachment. If transcription cannot run yet (for example the language model asset is still downloading), the capture is saved and pushed without a body and the transcript follows as a `capture.transcript` op.
- Photo: the image is saved to the App Group, its EXIF read and location reverse-geocoded (8.8), and it is uploaded in the background.

Every capture is written to SQLite and the outbox before the UI confirms. Nothing waits on the network.

Sync engine: flushes the outbox on launch, foreground, `NWPathMonitor` reporting a usable path, and in background refresh. Attachments go through a background `URLSession`. Pull follows each successful push.

Screens:

- **Inbox**: captures grouped by status (needs answer, needs approval, paused, waiting, recently actioned, failed), with image thumbnails.
- **Clarifications**: one thread per capture showing earlier rounds, then the open round's questions with structured controls (options can link out) and a text field on every question, an "anything else?" field and "Continue". Answering works offline.
- **Approvals**: plans awaiting a decision, each with its calls' summaries, tools and arguments; approve or reject each call (with an optional rejection reason) or approve the whole plan. Approve is disabled while that call's rejection reason is non-empty.
- **Activity**: what Donna did and why, with Undo.
- **Follow-ups**: scheduled follow-ups with their instruction and time, cancellable.
- **Memory**: search, view, edit, pin, confirm and delete memories.
- **Settings**: server URL, tool servers and approval rules, chat base URL and model, embedding base URL and model, sync status. The phone cannot assume the page origin, so login and Settings keep the server URL. The refresh token is kept in the Keychain. Adding an external MCP server is a web Settings flow; the phone lists the servers Core already has.

Tool calls render generically and tools are listed from `GET /api/tools`, so servers can be added or removed without an app release.

Badge: the app icon badge shows open clarification rounds plus plans awaiting approval plus paused captures. The server sends a badge-only APNs push (no alert or sound) when the count changes, combined with `content-available` so the app pulls; the app also sets the badge itself after each pull. No banner notifications at this stage.

Widgets: count of open clarifications and approvals; tap opens the relevant screen.

## 13. Later phases

### 13.1 E-ink dashboard (phase 7)

The server renders a 1-bit or greyscale PNG sized for the panel. Panels are listed in `config.yaml` in order. A tool panel names a server, a pure tool, its arguments, a title and which result fields to show, for example today's events or tasks due today. A core panel shows what needs attention. Target a TRMNL device with its bring-your-own-server firmware, or an Inkplate polling the same endpoint. Rendering stays server-side so the device only fetches an image.

### 13.2 Robots

Captures can be created via the API. A robot user has a long-lived credential, exchanges it at `POST /api/robots/token`, and calls the main HTTP API. Settings stores the operation IDs that robot may call. Capture `trust` comes from the request body and defaults to `untrusted`. Donna does not take in or send email; a robot can post whatever text an automation collected.

### 13.3 Watch app (stretch)

A watchOS app with its own capture and clarification answering. Until then, the App Intent works from the Watch through Siri.

## 14. Phases

| Phase | Scope | Done when |
| --- | --- | --- |
| 1. Foundations | Repo, CI, deploy, config loading, local `make dev`; API with sync, attachments, retention and captures; web scaffold, capture and inbox | A capture made in the web app appears in the web inbox |
| 2. Agent loop | Split the backend into Core, Agent, Tools and Memory; tool catalogue and MCP client; the agent loop; plan approval and execution; clarifications | A real capture is looked up, planned, approved in the web app, executed and finished with `done` |
| 3. Account, tools and intake | Account login; Settings wizard for external MCP servers; robot users on the main API | The user logs in, adds a tool server from Settings, and a robot can create a capture on the operations the user allowed |
| 4. Memory | Memory service, MCP server and screen; embeddings and hybrid search | Donna recalls a memory by paraphrase |
| 5. JavaScript, images, file arguments, approval rules and follow-ups | JavaScript MCP server; vision input; MCP file arguments; `auto` rules, activity log and undo; follow-ups | The gift-idea photo ends up appended to the right note after at most one question, using notes and web MCP servers the user added; an `auto` tool runs unprompted on a trusted capture and never on a tainted one; an undo request produces a reversal plan; a follow-up fires and checks current state |
| Templates, evals and tracing | After the web client is complete and before iOS: known MCP templates; eval runner and about 30 cases; OpenTelemetry tracing and MLflow | Eval pass^4 at least 80% on unambiguous cases; a round appears as one trace |
| Self-hosted inference | After the web client, evals and tracing are complete, and before iOS: home GPU serving for chat and embeddings | Smoke script succeeds over the tailnet |
| iOS app | After the web client, evals, tracing and self-hosted inference are complete: iOS scaffold, sync, capture (text, voice with on-device transcription, photo, App Intent, share extension), approvals, clarifications, activity, memory, follow-ups, badge pushes and widgets | A capture made in flight mode appears on the server after landing, without opening the app; a clarification can be answered offline |
| 7. Dashboard | Renderer and device | Wall display refreshes with tasks, events and pending items |

## 15. Open questions

None at present.
