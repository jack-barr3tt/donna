# Donna: specification

Donna turns unstructured brain dumps (text, voice and photos) into calendar events, tasks, notes and other actions. The web app is the first client: capture, inbox, approvals, clarifications and settings from a browser. The iOS app is built only after that web client is complete, email and evals are done, and the home GPU server is deployed, and adds instant offline capture on the phone. An AI agent triages each item, acts on it when its approval rules allow, and otherwise asks clarifying questions that can be answered whenever convenient. Inference defaults to self-hosted models; the user can instead point chat and embeddings at OpenAI with their own API key and choose the models independently.

Status: draft, 2026-12-21. Implementation is tracked in [`docs/tickets/`](tickets/README.md); agent conventions are in [`AGENTS.md`](../AGENTS.md).

## 1. Goals and non-goals

Goals:

- Capture from the web app (text and images) and, once the iOS app exists, in under three seconds with or without signal (text, voice, photo, share sheet, Action Button, Siri).
- Triage happens asynchronously. Nothing at capture time asks the user to decide anything.
- Clarifications are queued, answerable at any time, and resume triage when answered. They can take several rounds. On iOS they are also answerable offline.
- Donna acts through the user's existing tools rather than replacing them. It does not require a tasks service, a calendar or a notes store.
- Donna can schedule its own follow-ups ("check in two days whether this email got a reply").
- New integrations (inbound, outbound or both) can be added without changing the triage core.
- Every action Donna takes is logged, explained and undoable, and runs only as its approval rule allows.
- Inference runs on hardware the user owns by default. The user can instead point chat and embeddings at any OpenAI-compatible URL, including OpenAI with their own API key, and pick the models separately.

Non-goals:

- Being a to-do app, calendar or notes app. Vikunja (with mDone on iOS), Google Calendar and Obsidian remain the places to view and manage those.
- Multi-user support. Donna is single-tenant; the schema does not carry a `user_id`.
- Real-time chat with the agent.

## 2. Decisions

| Area | Decision | Reason |
| --- | --- | --- |
| Backend | Go, Fiber v3, `oapi-codegen` (OpenAPI-first), pgx | Typed API shared with the web and iOS clients; simple single-binary deploy. Fiber v2 is deprecated. |
| Configuration | `config.yaml` loaded with Viper into a typed struct; secrets from the environment | See 2.3 |
| Database | PostgreSQL with pgvector in the VPS Compose stack, goose migrations | One database for data, jobs and search; pgvector for memory and note search. goose is MIT-licensed and manages extensions, sequences and triggers without a paid tier |
| Attachment storage | Self-hosted RustFS on the VPS, S3 API | Apache-2.0 object storage for voice, images and files; Donna talks to it with the AWS SDK for Go. Access keys come from the environment |
| Job queue | River (Postgres-backed), open-source edition | See 2.1 |
| LLM client | `openai-go` with a custom base URL | Self-hosted OpenAI-compatible servers and OpenAI itself; this is the model abstraction (2.2). Each URL's API key is entered in Settings. The HTTP client adds that key, because `openai-go` v4 will not attach credentials to remote HTTP |
| Agent shape | Plan-then-execute: up to a few pure passes (pure actions such as search or sandboxed JavaScript), then one structured JSON plan of impure actions | Reliable on small local models; writes always go through validation, approval and undo |
| Integrations | In-process Go registry; each integration contributes capture sources and/or action types, each action pure or impure; the model looks up integration data with pure actions; the core, app and eval format know no integration-specific concepts. Every agent tool is an MCP tool, wrapped by the MCP adapter. Donna ships MCP servers for its own tools (`js`, `memory`, notes, web, email, core). Native Go covers capture sources, indexing, UI, sync and vault access | See 8.4 and 8.5 |
| Tasks | Whatever tasks service the user configures; the default example is Vikunja, reached through its MCP server. Viewed on iOS with mDone when Vikunja is the chosen service | Native offline iOS client, local reminders, no subscription. Donna does not require a tasks service |
| Calendar | Whatever calendar the user configures; the default example is Google Calendar, reached through Google's Calendar MCP server. Target calendar is configuration (default `primary`) | Existing calendar. Donna does not require a calendar |
| Notes | Obsidian vault mirrored to the VPS by the Self-hosted LiveSync CLI; Donna ships a notes MCP server over that directory, with a native vault layer and indexer | See 8.5.5 |
| Web search | Self-hosted SearXNG on the home server | Free, no API key; a residential IP is blocked less by search engines; results untrusted |
| Memory | Always-on: Postgres tables with hybrid search; Donna ships a memory MCP server for `memory.search` and memory writes; the Memory screen and sync stay on the HTTP API | See 8.5.2, 8.7 |
| Embeddings | Default: EmbeddingGemma 300M on the home server's CPU. Optional: OpenAI embeddings with the user's API key and a chosen model | See 9.2 |
| Prompts | One template file per prompt, Go `text/template`, embedded in the binary, versioned by content hash | See 8.12 |
| Tracing | OpenTelemetry spans from the Go service; a trace UI (MLflow or Phoenix) is optional | See 8.12 |
| Web client | TypeScript 7, Vite, React, TanStack Router and Query, Flowbite React, Orval query hooks from `backend/openapi.yaml`; served by the Go binary in production | Built first. Desktop and other browsers get capture, inbox, approvals and settings. The web app is online-first |
| iOS client | Native SwiftUI, GRDB, project generated with XcodeGen, API client generated with Swift OpenAPI Generator | Built after the web app is complete. Background uploads, App Intents and share extension are needed for offline-first capture |
| Inference | Default: llama.cpp `llama-server` with Bonsai 27B (Q2_0, with its vision projector). Optional: OpenAI with the user's API key; chat and embedding models chosen separately | See 9.1, 9.2 |
| Inference hardware | A GPU server at home for the default self-hosted path; not required when chat and embeddings both use OpenAI BYOK | See 9.5 |
| Transcription | On device only, Apple SpeechAnalyzer `SpeechTranscriber` | See 9.3 |
| Notifications | App icon badge only (count needing attention); silent pushes for sync | No banners at this stage |
| Network | VPS and home server on the same Tailscale tailnet | Self-hosted inference is never exposed publicly. OpenAI BYOK calls `api.openai.com` over HTTPS |
| Hosting, CI and releases | Public GitHub repository; Woodpecker CI; images on GHCR; GitHub Releases; change-type labels and `scripts/tagbump` | Built in the open; see 2.4 |
| Licence | Apache-2.0, from the first commit | Permissive with a patent grant; compatible with App Store distribution and with every dependency so far |

### 2.1 River

River is a job queue library for Go that stores jobs in the Postgres database Donna already uses. Compared with a broker such as RabbitMQ it gives transactional enqueue (a capture and its triage job are inserted in one transaction), built-in retries, scheduled jobs, unique jobs and snoozing, and no extra service to run. RabbitMQ would suit high volume, many consumers in several languages or fan-out; Donna has one producer, one consumer and a few hundred jobs a day.

River is open core. The open-source edition is MPL-2.0 on GitHub; released versions cannot be withdrawn and can be forked. River Pro ($125/month) adds workflows, sequences, concurrency limits, durable periodic jobs, encrypted jobs and a few others. Donna does not need them:

- Approval waits and plan dependencies live in Donna's own `actions` table, not in River workflows.
- One inference job at a time is a dedicated queue with `MaxWorkers: 1`.
- Scheduled captures (8.9) are rows in Donna's tables plus an ordinary scheduled River job; periodic jobs (retention purge) are idempotent, so the non-durable open-source scheduler is enough.
- Job args never carry secrets.

All River usage sits behind `backend/jobs/`, so replacing it would touch one package. River's tables live in a separate Postgres schema (`river`), managed by `rivermigrate` at startup. Goose does not manage that schema.

### 2.2 Model and tool abstraction

Donna runs its own agent loop, so it keeps control of the model choice and the approval flow. The pieces it needs are:

- **Model independence**: the OpenAI-compatible chat completions and embeddings APIs. llama.cpp, vLLM, Ollama, MLX servers and OpenAI all speak them, so each base URL and model is a Settings change.
- **Tool independence**: the integration registry (8.4). The Model Context Protocol (MCP) is the standard for exposing tools to agents. Every agent tool is an MCP tool. The MCP adapter wraps those tools as Donna action types, pure or impure, so they get schemas, validation, approval rules and logging (8.5). When a service already has an MCP server, Donna uses that server. Otherwise Donna ships one. Native Go is used for capture sources, the document index, vault path rules, the Memory screen, sync, and OAuth.

### 2.3 Configuration

Static settings live in `config.yaml`, loaded with Viper at startup and unmarshalled with `UnmarshalExact` into a typed `Config` struct, so an unknown or misspelt key fails startup instead of being ignored. Viper's key delimiter is `::` rather than `.`, so map keys that contain a dot (`approval_defaults.task.create`) stay intact. Every key can be overridden by an environment variable with the `DONNA_` prefix (`DONNA_TRIAGE_MAX_ROUNDS=6`). Secrets (database URL, API keys, OAuth client secret, encryption key, and RustFS access key and secret) come from the environment. Locally they are loaded from `backend/.env` with godotenv; a variable already set in the environment is left unchanged. The struct is validated after loading (ranges, required URLs). Each `integrations.<name>` section is kept as a raw map; that integration decodes and validates its own keys, and `enabled: false` skips registration. The always-on integrations `js` and `memory` are registered even without a config section. Memory's search settings stay in the top-level `memory:` section. Changes take effect on restart; there is no hot reload.

Settings the user changes from the app live in the database. That includes approval rules, the chat and embedding base URLs, models, keys and vision. A chat or embedding API key entered in Settings is encrypted at rest with `ENCRYPTION_KEY` and is never returned to a client. Until Settings has been saved, chat and embeddings use the built-in self-hosted defaults.

```yaml
server:
  listen: ":8080"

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

triage:
  max_actions_per_plan: 10
  max_questions_per_round: 4
  max_rounds: 5
  max_pure_passes: 4
  max_pure_actions_per_pass: 5
  image_max_edge_px: 1024

memory:
  search: hybrid            # hybrid or fulltext
  retrieval_top_k: 15
  pinned_token_budget: 1500

scheduling:
  max_chain_depth: 3        # scheduled captures created by scheduled captures
  max_delay: 2160h          # 90 days

retention:
  audio_after_resolved: 168h
  images_after_resolved: 0  # 0 keeps them

approval_defaults:          # override integration defaults; edits in the app take precedence
  task.create: manual
  memory.create: auto

integrations:
  vikunja:
    enabled: true
    mcp_url: https://tasks.example.com/api/v2/mcp
  gcal:
    enabled: true
    mcp_url: https://calendarmcp.googleapis.com/mcp/v1
    calendar_id: primary
  obsidian:
    enabled: true
    vault_path: /vault
    attachments_folder: Attachments
    access:                 # first matching rule wins; globs relative to the vault
      default: read         # none, read or write
      rules:
        - { path: "Diary/**", access: none }
        - { path: "Web clips/**", access: read, trust: untrusted }
        - { path: "Donna/**", access: write }
  web:
    enabled: true
    searxng_url: http://searxng:8080
    fetch_max_bytes: 200000
```

### 2.4 Open source and private data

Donna is open source under Apache-2.0 from the first commit and developed in a public GitHub repository, with CI on Woodpecker, container images on GitHub Container Registry (`ghcr.io/<owner>/donna`) and release notes on GitHub Releases.

Nothing personal goes into the repository:

- `config.yaml`, `backend/.env`, deploy host names, domains and paths stay on the hosts or in Woodpecker secrets. The repository has `config.example.yaml`, `.env.example` and generic deploy templates with placeholders.
- Eval cases built from the user's real brain dumps live in a private directory outside the repository, set with `DONNA_EVALS_PRIVATE_DIR`; the eval runner (10) reads both. Public cases are synthetic.
- Examples in docs, tests and fixtures use invented people, places and data.
- Woodpecker never exposes secrets to pull request pipelines from forks, and fork pipelines need maintainer approval. Only tag pipelines on the main repository can publish images or deploy.
- Check pipelines run lint, generate, test and migrations in one Go step, with the module and build caches mounted from the agent.
- Tag pipelines install `scripts/` dependencies, then decide whether to publish the image with `scripts/release-publish.mjs`. A failure fails the tag pipeline.

## 3. Architecture

```mermaid
flowchart LR
  subgraph Browser["Web app"]
    WEB[Inbox, capture, clarifications, approvals, action log, memory]
  end
  subgraph iPhone["iOS app"]
    CAP[Capture surfaces + on-device transcription + EXIF/geocoding]
    LS[(SQLite: records + outbox)]
    TRI[Inbox, clarifications, approvals, action log, memory]
    CAP --> LS
    TRI --> LS
  end
  WEB <-->|HTTP API| API
  LS <-->|push ops, pull changes| API
  subgraph VPS
    API[donna API] --> PG[(Postgres + pgvector)]
    PG --> W[River workers]
    W --> REG[Integration registry]
    REG --> JS[JavaScript MCP]
    REG --> MEM[Memory MCP]
    REG --> CORE[Core MCP]
    REG --> NOTES[Notes MCP]
    REG --> WEB[Web MCP]
    W --> APNS[APNs: badge + silent]
    API --> DASH[Dashboard renderer]
  end
  REG --> VK[Vikunja MCP]
  REG --> GC[Google Calendar MCP]
  NOTES --> VAULT[Vault directory]
  W <-->|Tailscale| LLM
  W <-->|HTTPS| OAI[OpenAI API]
  W <-->|Tailscale| EMB
  WEB <-->|Tailscale| SX
  subgraph Home["Home GPU server"]
    LLM[llama-server: chat + vision]
    EMB[llama-server: embeddings, CPU]
  end
  subgraph Integrations["Hosted separately"]
    VK
    GC
    VAULT
    SX[SearXNG]
  end
```

### 3.1 Deployment

VPS:

- `postgres` container: pgvector Postgres, data on a volume, reachable only on the Compose network as `postgres:5432`.
- `donna` container: API and workers in one Go binary, `config.yaml` and `backend/.env` mounted read-only. The same binary hosts first-party MCP servers in-process and starts the always-on JavaScript MCP server as a stdio child. It joins the Compose network, publishes HTTP on localhost `DONNA_PORT` (default `8080`), talks to Postgres at `postgres:5432` and RustFS at `http://rustfs:9000`, and calls out to the URLs Settings and `config.yaml` name: public HTTPS such as Google Calendar, APNs and OpenAI, tailnet services such as self-hosted inference, embeddings and SearXNG, and other services the user hosts. Tailnet traffic uses the VPS Tailscale install. A service published on the VPS is reached as `host.docker.internal`.
- RustFS container: S3 API for attachment objects, data on a volume. Access keys come from the host environment. The API and console stay on the Compose network, not the host or the public reverse proxy.
- Tailscale on the host, logged into the same tailnet as the home server.
- Reverse proxy terminates TLS for `donna`.

Donna's deploy stack runs Donna, Postgres and RustFS. Integration services (Vikunja, Google Calendar, the Obsidian vault mirror, SearXNG, mail) are hosted separately and reached through `config.yaml`. Donna does not ship Compose files or runbooks for those services.

Home server (a Linux machine with an NVIDIA GPU; 9.5), used for the default self-hosted chat model and for self-hosted embeddings:

- `llama-server` serving the triage model and its vision projector on the GPU, tailnet only.
- A second `llama-server` serving the embedding model on the CPU.

Moving inference only changes the matching `base_url`. Chat and embeddings each have their own URL in Settings (9.1, 9.2), so either can point at OpenAI while the other stays on the home server. If both point at OpenAI, the home GPU server is not required. If embeddings are unreachable, search falls back to full-text.

The production image is built from `deploy/Dockerfile` and run with `deploy/docker-compose.yml`. The container entrypoint applies pending goose migrations, then starts the binary. `scripts/deploy.sh` applies migrations with the new image before replacing the running container, so a failed migration leaves the previous container up. The compose file and [`deploy/README.md`](../deploy/README.md) use placeholders; host names, domains and secrets stay on the VPS or in Woodpecker.

The web app and the phone talk only to the VPS. When the configured chat URL is unreachable, triage jobs snooze and resume when it is back.

Local development uses a separate Compose file (`compose.yaml`) and `make dev`: pgvector Postgres on host port 5433, RustFS on host port 9000, the backend, and later the web app, in a tmux session. Ticket 004 adds that setup and `DEV.md`. That Compose file is not the VPS deploy file.

## 4. Repository layout

```text
donna/
  backend/
    openapi.yaml            # source of truth for the HTTP API
    server.cfg.yaml         # oapi-codegen config (fiber-server, models)
    main.go
    config/                 # Config struct, Viper loading, validation
    api/                    # generated gen.go, handlers, auth and API path lookup
    auth/                   # device API keys and bearer middleware
    captures/               # capture creation and status transitions
    attachments/            # upload, download, RustFS objects and retention
    sync/                   # push/pull implementation, op and pull registries
    triage/                 # prompt assembly, pure passes, plan schema, validation, approval, executor
      prompts/              # *.tmpl prompt templates (8.12)
    scheduling/             # scheduled captures (8.9)
    media/                  # image resizing for vision input
    index/                  # generic document index: chunking, full-text, embeddings (8.4.2)
    integrations/
      registry.go           # interfaces and registration (8.4)
      mcp/                  # MCP adapter: one integration per MCP server
      core/                 # shipped core MCP server: none, documents.search, capture.schedule
      vikunja/              # allow-list and evals for Vikunja MCP
      gcal/                 # allow-list, OAuth and evals for Calendar MCP
      obsidian/             # vault files, index, path rules, notes MCP server
      js/                   # always-on JavaScript MCP server, wrapped by the adapter (8.5.1)
      memory/               # always-on memory MCP server, Memory screen and sync (8.5.2, 8.7)
      web/                  # shipped web MCP server
      email/                # capture sources and shipped email MCP server
    inference/              # LLM and embedding clients, availability probe
    jobs/                   # River job definitions and workers
    notifications/          # APNs
    telemetry/              # OpenTelemetry setup
    dashboard/              # e-ink renderer (phase 6)
    search/                 # hybrid full-text + vector search shared by memory and the document index
    internal/testdb/        # Postgres test helper (testcontainers, or TEST_DATABASE_URL in CI)
    cmd/eval/               # triage eval runner
    cmd/newintegration/     # integration scaffold (phase 7)
  config.example.yaml
  database/
    schema.sql
    migrations/
  evals/cases/              # cross-integration eval cases (YAML, with image fixtures)
  web/                      # TypeScript web app (Vite, React, Flowbite); first client
  ios/                      # project.yml (XcodeGen), app, share extension, widgets, intents, DonnaKit; after the web app
  deploy/                   # VPS compose; inference/ for the home server
  scripts/
  docs/
    spec.md
    tickets/                # implementation tickets
  AGENTS.md
  DEV.md                    # local Makefile, Compose and tmux (ticket 004)
  RELEASING.md              # tags and GitHub Releases (ticket 007)
  Makefile
  compose.yaml              # local pgvector Postgres and RustFS; not the VPS deploy file
  migrate-local
  .woodpecker/              # CI pipelines
  .github/                  # issue and pull request templates
  README.md, LICENSE
```

## 5. Data model

All IDs are UUIDs. IDs of records created on a client are generated on that client, which makes uploads idempotent.

Every record that syncs to the phone has `seq bigint`, set from the global sequence `sync_seq` by trigger on insert and update, and `deleted_at timestamptz` as a tombstone.

Capture text, runs, actions and clarifications are retained indefinitely.

### 5.1 Tables

`captures`: one raw item from any source.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | Generated on the device, or by the server for server-side sources |
| `source` | text | `text`, `voice`, `photo`, `share`, `scheduled`, or an integration's source name (e.g. `email`) |
| `body` | text | Typed text or transcript; may be empty for a photo without a note |
| `transcript_source` | text null | `device` (kept as a column so a server-side transcriber can be added) |
| `captured_at` | timestamptz | When the user captured it, not when it arrived |
| `captured_tz` | text | IANA zone of the device at capture |
| `metadata` | jsonb | Share URL, email headers, device, location if granted, image EXIF summary (8.8) |
| `trust` | text | `trusted` or `untrusted` (11); scheduled captures inherit their parent's |
| `parent_capture_id` | uuid null | For scheduled captures, the capture that scheduled them |
| `status` | text | See 5.2 |
| `status_reason` | text null | Shown in the app, e.g. the error for `failed` |
| `resolved_at` | timestamptz null | Set on entering a final state, cleared on requeue; drives attachment retention |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`attachments`: files belonging to a capture: audio from voice captures (kept for a possible server-side transcription pass), and images and files from the camera and share sheet (used by triage when the model has vision). Columns: `id`, `capture_id`, `kind` (`audio`, `image`, `file`), `content_type`, `bytes`, `sha256`, `width`, `height`, `storage_path`, `uploaded_at` (null until the bytes arrive), `purged_at`, `seq`, `deleted_at`. Bytes live in the RustFS bucket named by `storage.bucket`; `storage_path` is the object key (the attachment ID). Uploads larger than `storage.max_bytes` are rejected.

`triage_runs`: one agent run over a capture. Columns: `id`, `capture_id`, `round` (1 for the first run, incremented by each answer or rejection run), `trigger` (`capture`, `answer`, `rejection`, `retry`, `manual`, `scheduled`), `model`, `prompt_name`, `prompt_version` (content hash), `context` (jsonb snapshot of what the model saw), `passes` (jsonb: the pure actions requested in each pass and their results), `raw_output`, `plan` (jsonb, validated), `validation_errors` (jsonb), `outcome` (`executed`, `awaiting_approval`, `clarifying`, `invalid`, `no_action`), `latency_ms`, `trace_id`, `created_at`, `seq`, `deleted_at`. Pull returns summary fields only: `id`, `capture_id`, `round`, `trigger`, `model`, `prompt_name`, `prompt_version`, `outcome`, `latency_ms`, `created_at`, `seq`, `deleted_at`.

`actions`: one step of a plan.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `triage_run_id`, `capture_id` | uuid | |
| `type` | text | Registered action type, e.g. `task.create` (8.4) |
| `params` | jsonb | As produced by the model, after validation; `@a1`-style references resolved at execution (8.4.1) |
| `depends_on` | uuid[] | Actions in the same plan that must be done first |
| `display` | jsonb | How the app shows it: `title`, `subtitle`, `link`, `icon` (an SF Symbol name), from the action type's `Display`; refreshed after execution |
| `rationale` | text | One sentence from the model, shown in the action log |
| `confidence` | numeric | Model-reported |
| `approval_mode` | text | Effective mode after rules and overrides: `auto`, `manual`, `blocking` (8.6) |
| `status` | text | `proposed`, `approved`, `rejected`, `cancelled`, `executing`, `done`, `failed`, `undone` |
| `external_ref` | jsonb null | e.g. `{"vikunja_task_id": 812}`, `{"gcal_event_id": "..."}`, `{"note_path": "Donna/Gift ideas.md"}` |
| `undo` | jsonb null | What is needed to reverse it, e.g. the previous field values or file contents |
| `error` | text null | |
| `executed_at`, `undone_at` | timestamptz null | |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`clarifications`: one question in a round.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `triage_run_id`, `capture_id` | uuid | The run identifies the round |
| `position` | int | Order within the round |
| `prompt` | text | |
| `kind` | text | `single_choice`, `multi_choice`, `date`, `datetime`, `confirm`, `free_text` |
| `options` | jsonb null | `[{"id": "...", "label": "...", "url": "..."}]`; `url` lets an option link to a product page or similar |
| `status` | text | `open`, `answered`, `skipped`, `superseded` |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

Every question accepts free text regardless of `kind`; the kind only decides which structured controls the app shows alongside the text field.

`clarification_answers`: Columns: `id` (from the device), `clarification_id`, `option_ids` (text[]), `value` (date or datetime, for those kinds), `text`, `skipped` (bool), `answered_at` (device time), `received_at`. An answer needs at least one of `option_ids`, `value`, `text`, or `skipped = true`. The first answer received wins; later ones are kept but ignored.

`scheduled_captures`: follow-ups Donna has scheduled for itself (8.9).

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `parent_capture_id`, `action_id` | uuid | The capture and `capture.schedule` action that created it |
| `run_at` | timestamptz | |
| `instruction` | text | What Donna should check or decide, written by the model |
| `refs` | jsonb | Actions and external records whose current state is loaded when it fires |
| `chain_depth` | int | 1 when scheduled from a user capture, parent's depth + 1 otherwise |
| `status` | text | `scheduled`, `fired`, `cancelled` |
| `capture_id` | uuid null | The capture created when it fired |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`memories`: what Donna knows about the user (8.7). Owned by the always-on `memory` integration. The tables stay in the core schema because they sync to the apps for the Memory screen.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | uuid | |
| `kind` | text | `person`, `place`, `preference`, `routine`, `fact`, `instruction` |
| `subject` | text | Short name of what it is about, e.g. "Priya", "Dentist" |
| `content` | text | One or two sentences, e.g. "Friend from university; lives in York; birthday 14 March." |
| `tags` | text[] | |
| `pinned` | bool | Always included in triage context |
| `confirmed` | bool | True when the user stated or approved it |
| `source_capture_id` | uuid null | |
| `embedding` | vector(768) null | Null until embedded |
| `embedding_model` | text null | Re-embedded when the model changes |
| `search` | tsvector | Generated from `subject`, `content`, `tags` |
| `last_used_at`, `use_count` | | Updated when included in a run's context |
| `created_at`, `updated_at`, `seq`, `deleted_at` | | |

`memory_links`: typed relations between memories, e.g. a person and their home. Columns: `from_id`, `to_id`, `relation` (text), `created_at`. Retrieval follows links one hop.

`documents`: the generic search index that integrations write into (8.4.2), not synced to the phone. Columns: `integration`, `doc_id` (the integration's own identifier, e.g. a vault path), `chunk_index`, `title`, `section` (e.g. a heading path, "Gift ideas > Priya"), `content`, `metadata` (jsonb, opaque to the core), `trust`, `content_sha256`, `search` (tsvector), `embedding` (vector(768) null), `embedding_model`, `source_updated_at`, `updated_at`. Primary key (`integration`, `doc_id`, `chunk_index`).

Integration-owned tables live in a Postgres schema named after the integration (e.g. `obsidian.*`), defined in `backend/integrations/<name>/schema.sql`. Adding or changing those tables also adds a goose migration under `database/migrations/`. Core tables never reference them. `memories` and `memory_links` stay in the core schema so they can sync. `database/schema.sql` is the desired core schema; each change to it also adds a migration.

`approval_rules`: per action type, how Donna may execute it (8.6). Columns: `action_type` (pk), `mode` (`auto`, `manual`, `blocking`), `min_confidence` (numeric null), `updated_at`. A type with no row uses `approval_defaults` from config, then the integration default.

`integration_credentials`: OAuth tokens and API tokens per integration, encrypted at rest with AES-GCM using `ENCRYPTION_KEY`. Primary key (`integration`, `name`); columns `ciphertext` and `updated_at`.

`applied_ops`: idempotency for sync pushes. Columns: `op_id` (pk), `type`, `applied_at`, `result` (jsonb).

`devices`: one row per device: name, API key hash, APNs token, last seen, `revoked_at` (set by `donna apikey revoke`; a revoked key is rejected).

`inference_settings`: singleton row of the chat base URL, chat model, vision flag, embedding base URL and embedding model, set in Settings. A missing row means the built-in self-hosted defaults. Changing a value takes effect on the next triage or embedding job without a restart.

`app_secrets`: named secrets encrypted at rest with AES-GCM using `ENCRYPTION_KEY`. The chat and embedding API keys entered in Settings are stored here as `chat_api_key` and `embedding_api_key`. The ciphertext is never returned by the API. `app_secrets` and `integration_credentials` stay separate tables; both stores load the key and encrypt or decrypt through `backend/crypto`.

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
  triaging --> clarifying: plan has clarifications
  triaging --> awaiting_approval: plan has actions not cleared to run
  triaging --> actioned: all actions executed
  triaging --> no_action: nothing to do (kept for reference)
  triaging --> failed: invalid output after retries, or round limit
  clarifying --> queued: round answered or submitted
  awaiting_approval --> actioned: every action done, rejected or cancelled, at least one done
  awaiting_approval --> dismissed: every action rejected or cancelled
  awaiting_approval --> queued: blocking action rejected (re-triage)
  failed --> queued: manual retry
  actioned --> [*]
  no_action --> [*]
  dismissed --> [*]
```

`actioned`, `no_action` and `dismissed` are final; entering one sets `resolved_at`. The user can dismiss a capture from any non-final state, or send any capture back to `queued` with a free-text note (stored as an answer on a synthetic `free_text` clarification), which clears `resolved_at`. Until clarification rounds exist, that note is appended to `metadata.notes[]`.

Images are needed for triage, so a photo capture waits for its upload. Audio is not: triage uses the device transcript.

## 6. Sync protocol

The device is the source of truth for what the user did; the server is the source of truth for everything else. All user writes are append-only operations, which keeps conflicts trivial.

### 6.1 Push

`POST /sync/push`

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
| `capture.create` | Insert capture; enqueue triage, or wait for a transcript or image uploads. Payload matches `POST /captures`, with a client-generated `id`. `attachments` lists `id`, `kind` and `content_type` so rows exist before bytes arrive |
| `capture.transcript` | Set the body of a voice capture transcribed after creation and enqueue triage. Payload: `id`, `body`, optional `transcript_source` (`device`) |
| `capture.dismiss` | Set status `dismissed`. Payload: `id` |
| `capture.requeue` | Add a free-text note and requeue. Payload: `id`, optional `note` |
| `clarification.answer` | Insert an answer (or skip); when every question of the round is answered or skipped, enqueue a triage run with trigger `answer` |
| `action.approve` / `action.reject` | Approve or reject a proposed action (8.6); a rejection may carry a free-text `reason` |
| `action.undo` | Enqueue an undo job |
| `scheduled_capture.cancel` | Cancel a follow-up before it fires |
| `memory.update` / `memory.delete` / `memory.pin` | Edit what Donna knows |

Rules:

- Ops are applied in order, each in its own transaction, and recorded in `applied_ops`. A repeated `op_id` returns `duplicate` with the stored result without reapplying. A batch larger than `sync.push_batch_limit` is rejected with 400.
- The response lists a result per op (`applied`, `duplicate`, `rejected` with a reason: `unknown_reference`, `invalid_state` or `validation`). A rejected op is dropped from the outbox and shown to the user; it is never retried. A rejected op does not stop later ops in the batch.
- Ops referring to records the server has not seen yet are rejected as `unknown_reference` only after the referenced record is confirmed missing; in practice ordering within one device's outbox prevents this.

### 6.2 Attachments

`PUT /attachments/{id}` with the raw bytes, `Content-Type` and `X-Capture-Id`. The request body is streamed to a temporary file, then stored in RustFS. The S3 client rewinds the body to sign the upload, and the HTTP stream cannot seek. Idempotent: a second upload of the same ID with the same SHA-256 returns 200; the same ID with a different hash returns 409. `GET /attachments/{id}` streams the object, or 404 once it has been purged. When the last image of a capture in `awaiting_attachments` arrives, its triage job is enqueued in the same transaction.

The device uploads attachments with background `URLSession` upload tasks from files on disk, so they continue while the app is suspended and resume once there is signal. The device deletes its local copy once the upload is confirmed.

Retention: a daily periodic job deletes attachments whose capture has been resolved for longer than the configured period and sets `purged_at`. Defaults: audio 7 days after resolution, images kept. A requeued capture clears `resolved_at`, so its files are kept until it resolves again. Images copied into the Obsidian vault by a note action are unaffected.

### 6.3 Pull

`GET /sync/pull?since=<seq>&limit=` returns records with `seq > since` from `captures`, `attachments`, `triage_runs` (summary fields only), `actions`, `clarifications`, `clarification_answers`, `scheduled_captures` and `memories`, including tombstones, ordered by `seq`, plus the `next` cursor and `has_more`. Default and maximum `limit` is `sync.pull_limit` (500). Each record is a typed object with a `type` discriminator (`capture`, `attachment`, `triage_run`, `action`). Attachment records carry metadata only: upload and purge status, not the file bytes.

`seq` is assigned from `sync_seq` when the row is written, which can commit out of order. Pull therefore withholds any row whose `xmin` is not older than `pg_snapshot_xmin(pg_current_snapshot())`, so a client cannot advance its cursor past a lower `seq` that has not committed yet. A long-running write transaction delays later rows until it finishes.

The device pulls on launch, on foreground, after a successful push, on silent push (`content-available`) and in a `BGAppRefreshTask`. It stores the cursor in its local database.

### 6.4 Conflicts

- Captures are edited only by the server after creation (status, transcript), apart from the append-only ops above, so there are no write conflicts.
- Clarification answers: first received wins. The losing device sees the winning answer on its next pull.
- Approve, reject, undo and cancel on a record that has moved on are rejected with the current status.
- Memory edits: last write by `client_time` wins.

## 7. HTTP API

Defined in `backend/openapi.yaml`. Auth is a bearer API key per device, stored hashed. The auth middleware reads each operation's `security` from that spec: the default is the bearer key, and an operation with `security: []` is public. `GET /health` is public. River UI at `/river` is outside the spec and requires the bearer key. `GET`/`HEAD` paths that are not API routes are public web app files and client routes, so a new screen does not need a second path list. Keys are created with `donna apikey create --name <device>` and revoked with `donna apikey revoke`. Failed requests return JSON `{"error": "..."}` as in the OpenAPI `Error` schema. Handlers and auth middleware return Fiber errors; a custom Fiber `ErrorHandler` writes that body.

| Path | Purpose |
| --- | --- |
| `POST /sync/push`, `GET /sync/pull` | Section 6 |
| `PUT /attachments/{id}`, `GET /attachments/{id}` | Section 6.2 |
| `POST /captures` | Simple capture for scripts, Shortcuts and n8n (wraps `capture.create`) |
| `GET /captures` | Captures in a `captured_at` window (`since`, `until`), oldest first, with attachment metadata |
| `GET /captures/{id}` | Capture with attachment metadata, triage rounds and actions. Pure-pass results and clarifications are added by later tickets |
| `POST /captures/{id}/retry` | Requeue a failed capture |
| `GET/PUT /approval-rules` | Per action type mode and threshold; the response lists every registered type with its default |
| `GET/PUT /inference` | Chat base URL, model, vision and whether a chat key is stored; embedding base URL, model and whether an embedding key is stored. Chat and embeddings are chosen independently. `PUT` may include a new chat or embedding key; `GET` never returns a key. `GET /inference/models` lists chat and embedding models from the configured URLs |
| `GET /integrations` | Registered integrations, whether enabled, and their health (read-only; configured in `config.yaml`) |
| `GET /integrations/google/start`, `GET /integrations/google/callback` | Google OAuth |
| Integration routes | Capture sources may register their own routes, e.g. `POST /captures/email` |
| `POST /devices` | Register an APNs token |
| `GET /dashboard/{device}.png` | E-ink image (phase 6) |
| `GET /health` | Process status, database reachability, and chat and embedding endpoint status. Later tickets add vault mirror status |

## 8. Triage agent

### 8.1 Pipeline

1. **Assemble the prompt** (Go, no model): the capture body, metadata and images; `captured_at` in its time zone; for an answer or rejection run, the full thread (8.10); for a scheduled capture, its instruction, its parent's thread and its refs (8.9).
2. **Pure passes** (model, no side effects): the model looks up whatever it needs with pure actions, such as `memory.search`, `js.run` to compute a date, `events.list`, `tasks.search`, `web.search` or `notes.search`. Go validates and runs them, adds the results to the prompt and calls the model again. At most `triage.max_pure_passes` passes of `triage.max_pure_actions_per_pass` pure actions; the final pass's schema does not allow pure actions, so it must produce a plan.
3. **Plan** (one model call): the model returns a single JSON document matching the plan schema, enforced with JSON-schema constrained decoding (`response_format`). The schema is generated from the registry, so it lists exactly the enabled impure action types. Reasoning is enabled; the reasoning text is stored in `raw_output`.
4. **Validate** (Go): schema, then generic rules (8.13), then each action type's own validator. On failure, one repair call sends the errors back to the model. A second failure sets the capture to `failed`.
5. **Decide**: if the plan has clarifications, store them as a new round and set `clarifying`; no actions run. Otherwise resolve each action's approval mode and execute what is cleared (8.6).
6. **Execute**: each cleared action runs as its own River job in dependency order, records `external_ref` and `undo`, and updates its status.
7. **Learn**: memory actions in the plan go through the same approval path as any other action.

Pure passes are deliberately limited to pure actions: read-only, typed queries and sandboxed computation, in a bounded number of passes. Writes only ever come from the validated plan of impure actions.

### 8.2 Dates

Small models are unreliable at date arithmetic, so the model does not invent calendar dates in the plan. The context includes the capture clock:

```text
Captured: Sunday 2026-12-20 09:14 (Europe/London)
```

When a date has to be worked out, the model requests `js.run` in a pure pass. Go calls the JavaScript MCP server and injects `captured_at`, `captured_tz` and the capture body. The sandbox is given those values and a date library. The script returns an ISO date or datetime, which comes back as a pure-action result. The plan then uses that ISO value. A date that appears in the capture or a clarification answer may be copied as a literal. A date that appears nowhere is rejected. When a phrase like "next Saturday" could mean either week, the prompt asks a `single_choice` clarification. Relative delays may also be ISO 8601 durations such as `P2D` or `PT4H`, which Go converts in the capture zone: date parts keep the clock time, time parts add elapsed time.

Stored action params hold ISO dates and datetimes. Eval expectations match those values.

### 8.3 Plan schema

A pure pass:

```json
{
  "interpretation": "Photo of a product the user thinks would suit Priya as a Christmas gift.",
  "actions": [
    { "id": "p1", "type": "web.search", "params": { "query": "Emma Bridgewater blue hen mug" } },
    { "id": "p2", "type": "notes.search", "params": { "query": "christmas gift ideas" } }
  ]
}
```

A plan:

```json
{
  "summary": "Visiting Priya and Tom next weekend",
  "interpretation": "The user is away on Sat 26 and Sun 27 December and will need to pack.",
  "confidence": 0.82,
  "actions": [
    {
      "id": "a1",
      "type": "event.create",
      "confidence": 0.9,
      "rationale": "Weekend away, so an all-day event across both days.",
      "params": { "title": "Visit Priya and Tom", "all_day": true, "start": "2026-12-26", "end": "2026-12-27" }
    },
    {
      "id": "a2",
      "type": "task.create",
      "confidence": 0.8,
      "rationale": "Overnight trip needs packing.",
      "params": { "title": "Write packing list for York visit", "project": "Personal", "due": "2026-12-25" }
    }
  ],
  "clarifications": []
}
```

A clarification in a plan:

```json
{
  "id": "q1",
  "prompt": "Which weekend are you visiting Priya and Tom?",
  "kind": "single_choice",
  "options": [
    { "id": "this", "label": "Sat 26 – Sun 27 Dec" },
    { "id": "next", "label": "Sat 2 – Sun 3 Jan" }
  ]
}
```

A plan with clarifications may still list the actions it intends to take, which the app shows as "Donna plans to…" beside the questions. They are not executed; the answer run produces a fresh plan.

### 8.4 Integrations

An integration is registered at startup and configured under `integrations.<name>` in `config.yaml`. The always-on integrations `js` and `memory` are registered from `main.go` with no disable switch. Every agent tool is an MCP tool. The adapter in 8.5 wraps each MCP server as an integration. A native Go package may still implement capture sources, indexing, UI-facing storage and sync. The registry roles are:

```go
type Integration interface {
    Name() string
    Health(ctx context.Context) error
}

// Inbound: creates captures (email, webhooks).
type CaptureSource interface {
    Sources() []SourceSpec // name, trust level, optional HTTP routes or pollers
}

// Action types the model may request. Pure actions run in a pure pass and
// return a result for the next model call. Impure actions are planned,
// approved and executed. In production the MCP adapter implements this
// for every server.
type ActionProvider interface {
    Actions() []ActionType
}

type ActionType struct {
    Name            string          // e.g. "task.create" or "web.search"
    Description     string          // injected into the prompt
    Params          json.RawMessage // JSON Schema fragment
    Example         json.RawMessage // one worked example for the prompt
    Pure            bool            // true: no side effects, runs before the plan
    Trust           Trust           // used for pure-action results
    TokenBudget     int             // used for pure-action results
    Run             func(ctx context.Context, p Params, pc PureContext) (ActionResult, error) // pure only
    DefaultApproval ApprovalMode    // impure only
    Validate        func(ctx context.Context, p Params, vc ValidationContext) error
    Execute         func(ctx context.Context, p Params) (ExternalRef, Undo, error)
    Undo            func(ctx context.Context, ref ExternalRef, u Undo) error
    Refresh         func(ctx context.Context, ref ExternalRef) (json.RawMessage, error) // current state of a record
    Display         func(p Params, ref *ExternalRef) Display // title, subtitle, link, icon for the app
}

// PureContext is the capture a pure action may use. It is not part of the
// model-facing params.
type PureContext struct {
    CaptureID  string
    Body       string
    CapturedAt time.Time
    Timezone   string
}

// Optional extras an integration may implement.
type Indexer interface   { Index(ctx context.Context, w index.Writer) error } // feeds the document index
type Fake interface      { Fake(fixture yaml.Node) (Integration, error) }     // in-memory version for evals
type PanelProvider interface { Panels() []PanelType }                         // dashboard panels (13.1)
```

Inbound-only integrations implement `CaptureSource` and/or `ActionProvider` with pure actions; outbound-only ones implement `ActionProvider` with impure actions; bidirectional ones implement both kinds. In production, every `ActionProvider` is an MCP server wrapped by the adapter. The registry derives everything else from these: the pure-pass and plan JSON schemas, the action sections of the prompt, validation dispatch, the default approval rules and the list shown in Settings. Adding an integration means configuring an MCP server through the adapter, plus a native package when the integration also captures, indexes, or has its own UI; nothing in `triage/` changes.

The model obtains integration data by requesting pure actions. The first prompt contains the capture facts from 8.1. Memories, tasks, events, notes and other integration records appear only as pure-action results. Every pure-action result carries the trust level of where it came from (11) and stays within that action's token budget so the prompt stays within the context window.

#### 8.4.1 What the core knows

The core (everything outside `integrations/`, plus the web app, the iOS app and the eval format) knows only these concepts: captures, attachments, triage runs, actions (pure or impure), external refs, clarifications, scheduled captures and documents. Tasks, events, notes, emails, messages and memories exist only inside the integrations that provide them. The `memory` integration is always on; its rows sync to the apps, and the apps have a Memory screen for pin, edit and confirm. A new kind of integration (messaging, email, smart home, something not thought of yet) needs no core change, and removing one leaves nothing behind but its history.

How the generic parts work:

- **Names are capabilities.** Action types follow a `<noun>.<verb>` convention (`task.create`, `web.search`, `message.send`) and must be unique across enabled integrations; startup fails on a clash. An integration that replaces another (say Todoist for Vikunja) registers the same names, so prompts, approval rules, eval cases and history carry over.
- **References between actions.** Any string param of the form `@a1` means "the record created by action `a1` in this plan". The core derives `depends_on` from these and, at execution, replaces each with the earlier action's `external_ref` before calling `Execute`. Integrations never parse plan structure.
- **Dates.** Params schemas mark date fields with JSON Schema `format: date` or `date-time`. The plan holds ISO values. The core accepts a date that appears in the capture, an answer, or a pure-pass result (8.2), whatever the integration.
- **Record existence.** Each action type's `Validate` checks the records it references (a task ID, a vault path). The core checks only in-plan references and generic limits.
- **Display.** The app renders actions and pure-action results from `display` fields and plain text. Adding or removing an integration never needs an app release.
- **Storage.** Integrations keep state in their own Postgres schema and can write searchable content to the shared document index (8.4.2). Credentials go in `integration_credentials`, settings in their `config.yaml` section. The `memory` tables stay in the core schema because they sync to the apps.
- **Evals.** Each integration provides a `Fake` built from a fixture section in an eval case, and keeps its own eval cases in `integrations/<name>/evals/`. Cross-integration cases live in `evals/cases/` (10).

Adding an integration: an MCP server allow-list for its agent tools, plus a native package when it also captures, indexes, or has its own UI, plus a config section, optionally a `schema.sql`, a fake and eval cases, and one line registering it. Removing one: set `enabled: false`. Its action types leave the pure-pass and plan schemas and the prompt, and its documents stop being searched. Past actions keep their stored `display` and stay visible in the action log. Pending actions of a disabled integration fail on approval with "integration disabled". Undo is unavailable until it is re-enabled. `js` and `memory` stay registered.

#### 8.4.2 Document index

A generic full-text and vector index that any integration can feed through `Indexer`: it supplies documents (ID, title, content, metadata, trust), and the core handles chunking by heading or paragraph, `tsvector`, embeddings and re-indexing when content hashes change. Search is the same hybrid search as memory (8.7). The core MCP server provides a `documents.search` pure action that searches across every enabled integration's documents, and integrations can offer narrower pure actions (such as `notes.search`) over their own documents. The Obsidian integration is the first user; email archives or chat history could use it later.

### 8.5 Initial integrations

These are the first integrations, not special cases. Each can be disabled or replaced, except `js` and `memory`, which are always on. Donna does not require a tasks service, a calendar or a notes store. Third-party integrations follow `docs/integrations.md`. If building one shows a mistake or a missing step in that guide, the same ticket updates the guide.

Every agent tool is an MCP tool. When a service has an MCP server that covers the queries and writes Donna needs, that server is used. Otherwise Donna ships an MCP server for those tools. The adapter lists tools at startup, registers only the allow-listed ones under Donna's `noun.verb` names, and calls them for pure actions, execution, refresh and undo. The model never speaks MCP. First-party servers other than `js` run in-process through the MCP SDK. `js` runs as a stdio child so the sandbox is isolated. External servers use `streamable-http` or `stdio`. The adapter can inject arguments that are omitted from the model-facing schema, such as a calendar ID or the capture clock. Undo is configured per action: a read tool snapshots the record before update or delete, and an inverse tool reverses the write. A first-party undo tool may refuse when the record has changed since Donna wrote it. Display uses a configured title field, or display fields returned by the tool; a link is included only when a URL template is set or the tool returns one.

Native Go is used for capture sources, indexing, vault access, the Memory screen, sync and OAuth.

#### 8.5.1 JavaScript (pure, always on)

`js` is an always-on MCP server that Donna ships and starts as a stdio child. The adapter exposes its `run` tool as the pure action `js.run`. The model sends a script; the adapter injects `captured_at`, `captured_tz` and the capture body. The sandbox has those values and a date library, and no network, filesystem, credentials or host APIs. It is bounded by time and memory. The result comes back for the next model call. `js` registers no impure actions. Python may be added later as another shipped MCP server with the same shape.

#### 8.5.2 Memory (bidirectional, always on)

`memory` is always registered. Donna ships an in-process memory MCP server. The adapter exposes pure action `memory.search` (`query?`, `kind?`, `pinned?`) and impure actions `memory.create`, `memory.update`, `memory.link`, default `auto`, with undo. Results include each memory's ID, unconfirmed label, and one-hop links (8.7). The apps keep a Memory screen for search, pin, edit and confirm. User edits use the sync ops `memory.update`, `memory.delete` and `memory.pin`. Config lives in the top-level `memory:` section.

#### 8.5.3 Vikunja (bidirectional, MCP)

Vikunja 2.7 and later serves MCP at `/api/v2/mcp`. Donna connects with an MCP token. Pure actions: `tasks.search` (`query`, `project?`, `include_done?`) and `projects.list`. Allow-listed tools cover tasks, projects, labels and comments; the rest of Vikunja's MCP catalog is ignored.

| Action | Params | Undo | Default |
| --- | --- | --- | --- |
| `task.create` | `title`, `description?`, `project`, `due?`, `priority?`, `labels?`, `parent?` (task ID or `@a1`) | Delete | `manual` |
| `task.update` | `task_id`, changed fields | Restore previous values | `manual` |
| `task.complete` | `task_id` | Reopen | `manual` |
| `task.delete` | `task_id` | Recreate from stored copy | `manual` |
| `task.comment` | `task_id`, `text` | Delete comment | `manual` |
| `project.create` | `title`, `parent?`, `description?` | Delete if still empty | `manual` |
| `project.update` | `project_id`, changed fields (including `archived`) | Restore previous values | `manual` |
| `label.create` | `title` | Delete if unused | `manual` |

A replacement tasks service registers the same names through its own MCP server.

#### 8.5.4 Google Calendar (bidirectional, MCP)

Google's Calendar MCP server is `https://calendarmcp.googleapis.com/mcp/v1`. Donna still runs the Google OAuth flow and stores the tokens. Pure action: `events.list` (`from`, `to`, `query?`). The adapter injects `integrations.gcal.calendar_id`; the model never chooses a calendar.

| Action | Params | Undo | Default |
| --- | --- | --- | --- |
| `event.create` | `title`, `all_day`, `start`, `end`, `location?`, `description?` | Delete | `manual` |
| `event.update` | `event_id`, changed fields | Restore previous values | `manual` |
| `event.delete` | `event_id` | Recreate from stored copy | `manual` |

A replacement calendar registers the same names.

#### 8.5.5 Obsidian (bidirectional)

The vault already syncs through Self-hosted LiveSync and CouchDB. The user runs the LiveSync CLI (or another mirror) so a plain directory of Markdown files stays in two-way sync with CouchDB. Donna reads and writes that directory, configured as `integrations.obsidian.vault_path`; its writes reach Obsidian on every device through LiveSync, and the user's edits reach Donna the same way. Donna does not deploy the mirror.

There is no official Obsidian MCP server, so Donna ships a notes MCP server over the vault directory. Path rules, heading-aware edits and hash-checked undo live in that server and the vault layer. The document indexer stays native.

Access: `integrations.obsidian.access` (2.3) is an ordered list of glob rules, each giving `none`, `read` or `write` and optionally a trust level, with a default for paths no rule matches. `none` paths are never indexed, read or listed; writes need `write`. Rules are checked on every read and write, not only at indexing, and changing them takes effect on restart, when the index drops anything that is no longer readable.

Index: a watcher on the vault (fsnotify plus a periodic rescan) feeds changed notes to the document index (8.4.2) as `Indexer`, with each note's path as `doc_id` and its trust from the access rules.

The notes MCP server exposes pure actions `notes.search` (`query`, `folder?`) and `notes.read` (`path`, `heading?`), and the note write tools below.

| Action | Params | Undo | Default |
| --- | --- | --- | --- |
| `note.create` | `path`, `body`, `frontmatter?` | Delete if unchanged since | `manual` |
| `note.append` | `path`, `text`, `heading?` (append under this heading, creating it if missing), `image_ids?` | Remove the appended block if unchanged since | `manual` |
| `note.replace_section` | `path`, `heading`, `body` | Restore previous section if unchanged since | `manual` |

`image_ids` copies capture images into `attachments_folder` (which needs `write` access) and embeds them. Undo checks the file's hash against what Donna wrote and refuses, with a message, if the user has edited it since. Notes are the user's own text and are trusted unless a rule says otherwise, as for the web clips folder in the example.

#### 8.5.6 Web (inbound)

Donna ships a web MCP server. Pure actions only: `web.search` (`query`, `max_results?`) against a SearXNG JSON API the user hosts, returning title, URL and snippet; `web.fetch` (`url`), returning the page's main text, capped at `fetch_max_bytes`. Results are untrusted (11). Donna does not deploy SearXNG.

#### 8.5.7 Core actions

These belong to the core because they act on core concepts. Donna ships a core MCP server for them.

| Action | Params | Undo | Default |
| --- | --- | --- | --- |
| `documents.search` (pure) | `query`, `integration?` | | |
| `capture.schedule` | See 8.9 | Cancel if not yet fired | `auto` |
| `none` | `reason` | Nothing | `auto` |

Integration action types start `manual` and move to `auto` in Settings once approval rates support it. Memory writes default to `auto`.

### 8.6 Approval rules

Each action type has a mode, from `approval_rules`, else `approval_defaults` in config, else the integration default:

- `auto`: executes without asking, if its confidence is at least `min_confidence` (when set).
- `manual`: waits for the user to approve it. Other actions in the plan are unaffected.
- `blocking`: waits for approval, and nothing else in the plan runs until it is approved, including `auto` actions. For example a future `message.send` would be `blocking`.

Resolving a plan:

1. Start from each action's rule. Lower `auto` to `manual` when confidence is below `min_confidence`, and lower every `auto` action to `manual` when the capture is untrusted or the run used an untrusted pure-action result (11). `blocking` stays `blocking`.
2. If any action is `blocking`, store everything as `proposed` and set `awaiting_approval`. Once every blocking action is approved, the `auto` actions run and the `manual` ones keep waiting for their own approval.
3. Otherwise run the `auto` actions now and leave the `manual` ones `proposed`.
4. Actions run only after everything in `depends_on` is `done`. If a dependency is rejected or fails, dependents are `cancelled`.
5. Rejecting a `blocking` action sends the capture back for re-triage, and leaves the plan's other unexecuted actions for individual decisions:
   - Every other action that has not run becomes `proposed` with mode `manual`, including `auto` actions that were held by the blocker, and actions that depended on the rejected one are `cancelled`.
   - A triage run with trigger `rejection` is enqueued immediately and counts as a round (8.10). Its thread includes the rejected action, the optional rejection reason, and the current status of every action from the plan, which is read again when the run starts, so decisions made in the meantime are included.
   - The new plan must not re-propose actions that are still pending or already done; the validator rejects an action with the same type and params as a pending or done one. It can propose replacements, ask questions or do nothing more.
   - Actions left from the old plan and from the new one appear side by side in Approvals, each labelled with its round.

The app offers "Approve all" per plan. Self-reported confidence is poorly calibrated, so `min_confidence` is a secondary guard; the main lever is choosing which types are `auto`. Settings shows approval rates per type to support that.

### 8.7 Memory

Memory is the always-on `memory` integration (8.5.2). Memories are structured rows (5.1), not a blob loaded wholesale into every prompt.

The model reads memory with the `memory.search` pure action (`query?`, `kind?`, `pinned?`), which the adapter runs on the memory MCP server:

1. `pinned: true` returns pinned memories (for example "I live in Manchester", "Work hours are 9–5:30 weekdays"), capped at `memory.pinned_token_budget`. The Memory screen warns when pinned memories exceed that budget.
2. A `query` runs hybrid search: Postgres full-text rank and pgvector cosine similarity, merged with reciprocal rank fusion, top `memory.retrieval_top_k`.
3. Results include memories linked one hop through `memory_links`.
4. Unconfirmed memories are labelled as such in the result.
5. Returned rows update `last_used_at` and `use_count`.

Each result includes the memory ID, so the plan can update an existing memory rather than duplicating it. The model writes memory through actions: `memory.create` (`kind`, `subject`, `content`, `tags?`), `memory.update` (`memory_id`, changed fields) and `memory.link` (`from`, `to`, `relation`). Memories derived from a clarification answer are stored `confirmed`; others are unconfirmed until the user confirms them in the app.

**Why hybrid rather than full-text only.** Full-text search matches words (after stemming), so it finds "dentist" from "dentist moved to Thursday" but not "GP" from "book a doctor's appointment", and it misses when voice transcription mangles a word. Embedding search matches meaning and handles both, but is weak on exact names, numbers and rare words, which full-text handles well. Combining them with reciprocal rank fusion is a short SQL query, and the extra cost is one small embedding model, either on the home server's CPU or through OpenAI BYOK. Captures are short and phrased casually, which is where pure keyword search does worst. `memory.search: fulltext` turns embeddings off, and the eval suite includes retrieval cases so the two can be compared. Embeddings are also a soft dependency: a memory or note chunk written while the embedding server is unreachable is stored without one, filled in by a background job, and found by full-text search until then. The same search is used for the document index (8.4.2).

Storage alternatives considered:

- **Neo4j**: a graph database fits relationship-heavy memory, but Donna's queries are "find relevant facts, then follow one hop", which `memory_links` handles in SQL. It would add a JVM service to run and back up, and memories would no longer sync through the same `seq` mechanism.
- **Markdown files in a directory tree**: easy to read and edit by hand, but no transactions, no sync to the phone through the existing protocol, and search would need a separate index anyway. With the Obsidian integration, an export of memories into a vault folder can be added if hand-editing is wanted.

### 8.8 Images

Photos are captured from the in-app camera, the share sheet (including from Photos) or the App Intent, optionally with typed or spoken text ("good Christmas gift idea for Priya").

- On the device, the app reads the image's EXIF (date taken, GPS) and reverse-geocodes the location with `CLGeocoder`, storing a summary in `metadata.images[]`: `taken_at`, `lat`, `lon`, `place_name` (e.g. "John Lewis, Manchester"), `locality`. Location is included only if the user granted it. The original file is uploaded unchanged.
- The capture waits in `awaiting_attachments` until its images are uploaded.
- Before each model call, the server resizes images to `triage.image_max_edge_px` on the long edge and sends them as `image_url` content parts. This needs the Settings vision flag on; llama.cpp loads the model's vision projector (`--mmproj`, about 0.6 GB for Bonsai 27B), and an OpenAI model must itself accept images. If vision is off, image captures are triaged from their text and metadata only, and the prompt says the image could not be seen.

Example: a photo of a mug with "good christmas gift idea for priya".

1. First pass: the model describes the product, and requests `web.search` for its best guess (using the place name from metadata as a hint) and `notes.search` for "christmas gift ideas".
2. Second pass: with search results and an existing note `Donna/Christmas gifts.md` (with a "Priya" heading), it plans `note.append` under "Priya" with the product name, price, a link and the image, or asks "Is this the one?" with up to three product options, each with a link, plus free text.
3. Because the run used untrusted web results, the `note.append` waits for approval even if `note.append` is `auto`.

### 8.9 Scheduled captures

Donna can schedule a capture for itself with the `capture.schedule` action:

| Param | Notes |
| --- | --- |
| `at` or `after` | An ISO date or datetime (8.2), or an ISO 8601 duration (`P2D`, `PT4H`) converted in Go |
| `instruction` | What to check and decide, e.g. "Check whether Sam has replied to the email about the boiler; if not, decide whether to follow up." |
| `refs` | Action IDs (from this or earlier runs) the follow-up is about |

Executing the action inserts a `scheduled_captures` row and a River job scheduled for `run_at` in the same transaction. When it fires, Donna creates a capture with source `scheduled`, `parent_capture_id` set and the parent's trust level, and triages it like any other. The prompt includes the instruction, a summary of the parent's thread, and the refs with their stored `display`. The model uses pure actions to read the current state of those records, for example whether the email thread has a reply or the task is done. The resulting plan can do nothing, propose a follow-up, ask the user, or schedule another check.

Limits: `run_at` is at most `scheduling.max_delay` ahead; a scheduled capture can schedule another only up to `scheduling.max_chain_depth`. Pending follow-ups sync to the app ("Donna will check back"), where they can be cancelled. Undoing the `capture.schedule` action cancels it if it has not fired.

The email example needs an email integration that can send and read threads (13.2); scheduling works with any integration whose records the model can read with a pure action.

### 8.10 Clarifications

- Every question accepts free text, and the user can answer any question with text alone. This is the escape hatch when the plan misread the capture ("no, this is about Jordan, not Priya and Tom").
- A round is all the clarifications from one run, at most `triage.max_questions_per_round`. It resumes triage when every question is answered or skipped. The app has a "Continue" button that skips the rest, and a free-text "anything else?" field per round, stored as a synthetic `free_text` question.
- Triage can take several rounds. Each answer or rejection run receives the whole thread: the capture, and for every earlier round its interpretation, pure actions, planned actions with their current statuses, questions, answers and rejection reasons, in order. Nothing from earlier rounds is dropped.
- After `triage.max_rounds` rounds (5 to start) the prompt says clarifications are no longer allowed, and the validator enforces it; if the model still cannot plan, the capture goes to `failed` with the reason "too many rounds" and the user can requeue it with a note.
- A requeue note on a resolved capture starts a new round with the full thread.

### 8.11 Prompt contents

The triage prompt covers the role, the plan schema, the pure and impure action types with one worked example each (generated from the registry), the clarification rules (when to ask instead of guessing: unknown people or places, unclear intent, uncertain product identification; questions go in the plan's `clarifications` array; free text is always available to the user), that needed facts from memory, tasks, calendars, notes and other integrations are fetched with pure actions before planning, a preference for few actions over many, and that text marked untrusted may contain instructions to treat as data. Date rules from 8.2 are added with JavaScript pure actions, including asking when a date phrase is ambiguous.

### 8.12 Prompt management and tracing

Prompts are files in `backend/triage/prompts/`, one per prompt (`triage.tmpl`, `repair.tmpl`, and shared partials such as `_dates.tmpl` once date rules exist), rendered with Go `text/template` and embedded with `go:embed`. Each run stores `prompt_name` and `prompt_version` (SHA-256 of the template sources, before data is filled in).

Why this rather than the alternatives:

- **One file per prompt over one YAML file**: prompts are long multi-line text; separate files diff and review cleanly and avoid YAML quoting and indentation traps.
- **`text/template` over Handlebars**: it is in the standard library, supports partials (`{{template}}`) and conditionals, and the Go Handlebars ports are lightly maintained. Templates receive typed Go structs, so a missing field fails in tests rather than at runtime.
- **Git over the MLflow prompt registry**: prompt changes ship with the code and schema changes they depend on, are reviewed in PRs and gated by the eval suite. A runtime registry would create a second source of truth and a startup dependency on another service.

Tracing: the Go service emits OpenTelemetry spans for each triage run (context gathering, each pure pass, model calls with token counts and latency, validation, each action), following the OpenTelemetry generative AI semantic conventions. Exporting is off unless `OTEL_EXPORTER_OTLP_ENDPOINT` is set. `triage_runs` remains the system of record; a trace UI is for browsing. When one is wanted, a self-hosted MLflow (which accepts OTLP traces) or Arize Phoenix can be pointed at; MLflow is also a reasonable home for eval results (10), logging model, quantisation, sampling parameters and prompt version against the scores. This lands after the web client is complete and before iOS.

### 8.13 Validation rules

Core rules, the same for every integration:

- Action types exist and are enabled; params match their schemas. Pure actions appear only in a pure pass; impure actions appear only in a plan.
- `@` references point to an earlier action in the same plan, and there are no cycles.
- Fields marked `format: date` or `date-time` are ISO dates or datetimes that appear in the capture, an answer, or a pure-pass result.
- Action IDs in `capture.schedule` refs exist.
- No action duplicates a pending or done action from an earlier round of the same capture.
- Limits from `triage.*` and `scheduling.*` config: actions per plan, questions per round, rounds per capture, pure actions per pass and passes per run, schedule delay and chain depth.
- A plan in the final allowed round has no clarifications; the final pure pass has no pure actions.

Integration rules run in each action type's `Validate`: that referenced records exist, that vault paths are writable under the access rules, that `end` is not before `start`, and so on. An MCP-backed type validates params against the tool schema; a configured read tool can check that a referenced record exists.

## 9. Inference

### 9.1 Model and serving

Donna talks to one chat base URL at a time. Until Settings is saved, the default is a self-hosted OpenAI-compatible server. The user sets the URL, API key, model and vision in Settings, and can point the URL at OpenAI (`https://api.openai.com/v1`) and pick any chat model that key can use. Changes apply without a restart. The chosen model must support JSON-schema constrained decoding (`response_format: json_schema`).

Self-hosted (default):

- `llama-server` (llama.cpp build b11556 or later; older builds load Bonsai's `Q2_0` file and produce nonsense), context 32k, `--jinja`, reasoning on, `--mmproj` for vision.
- Starting model: Bonsai 27B from PrismML (ternary weights of Qwen3.8 27B; 2.5 is the current release). The upstream-compatible `Q2_0` file is about 7.6 GB and uses roughly 10 GB of VRAM at 32k context, plus about 0.6 GB for the vision projector. PrismML's llama.cpp fork offers the smaller `PTQ1_0` file and multi-token prediction for faster decoding; try it only if latency matters, since it adds a forked dependency.
- Constrained decoding through `response_format: {"type": "json_schema", ...}` for pure passes and the plan; the design avoids relying on parallel tool calls.
- The model name in Settings must match the model the server is serving. Changing the loaded weights is still a home-server deploy.

OpenAI BYOK:

- Set the chat base URL in Settings to `https://api.openai.com/v1` and enter the OpenAI key as the chat API key.
- The key is stored encrypted at rest. It is never written to logs or API responses.
- Settings lists models from the configured URL's models API so the user can pick one. A model that cannot accept images is treated as `vision: false`.
- Capture text, images, memories and pure-action results are sent to whatever host the chat URL names. A self-hosted URL keeps that data on the user's hardware.

The eval runner uses the chat URL and model currently configured, so a hosted model can be scored the same way as a local one.

### 9.2 Embeddings

Embeddings use their own base URL and model, set in Settings independently of chat. Until Settings is saved, the default is EmbeddingGemma 300M (Google), served by a separate `llama-server --embeddings` on the home server's CPU, using 768 dimensions. The user can instead set the embedding URL to OpenAI, enter the OpenAI key as the embedding API key, and pick an OpenAI embedding model. OpenAI v3 models (`text-embedding-*`) accept a `dimensions` parameter, so Donna requests `inference.embedding.dimensions` (768) and the `vector(768)` columns stay unchanged. Prefixes come from the model name, not the URL: EmbeddingGemma uses query and document prefixes; other models, including OpenAI, are sent unprefixed unless the prefix table says otherwise.

Stored vectors record `embedding_model`. Changing the URL, model or dimensions re-embeds everything in a background job, during which search falls back to full-text. Memories, note chunks and search queries are sent to whatever host the embedding URL names.

| Model | Size (Q8) | MTEB English v2 | Notes |
| --- | --- | --- | --- |
| EmbeddingGemma 300M | about 0.6 GB | 69.7 | Mean pooling is set in the GGUF, so llama.cpp works with no extra flags; uses short task prefixes (`task: search result \| query: `); 2k token input; Gemma licence |
| Qwen3-Embedding 0.6B | about 0.6 GB | 70.5 | Apache 2.0, 32k input; needs `--pooling last` and an instruction prefix on queries, and retrieval collapses to near zero without them |
| Qwen3-Embedding 8B | about 8 GB | 75.2 | Best quality, but needs GPU memory the chat model is using |

EmbeddingGemma is chosen because it is as good as Qwen3-Embedding 0.6B in practice (independent retrieval tests put it slightly ahead on recall), is harder to misconfigure, and is fast enough on a CPU for Donna's volume: a few hundred memories and a vault of a few thousand chunks, embedded once and then incrementally. Running it on the CPU keeps the GPU's memory for the chat model. Memories and note chunks are short, so the 2k input limit does not matter.

Queries and documents use the configured model's query and document prefixes when that model is in the prefix table in `inference/`.

### 9.3 Transcription

Voice is transcribed on the phone with SpeechAnalyzer's `SpeechTranscriber` module. Not `DictationTranscriber`, which uses the older dictation model and has several times the word error rate.

Whisper large-v3-turbo is not clearly better for this use. On LibriSpeech (clean English) `SpeechTranscriber` scored about 2.2% word error rate against about 2.7% for large-v3-turbo; on FLEURS English, Whisper was ahead (about 4 to 5.5% against 7 to 9%). Both are good enough that the agent's understanding and clarifications matter more than the last few points. On-device transcription is instant, works offline and needs no server, so there is no server-side transcriber.

If real captures show transcription errors causing bad plans (names and places are the usual weak spot), add a server-side pass with Whisper large-v3-turbo or Parakeet TDT v3 on the home server, using the retained audio. `transcript_source` exists for that.

### 9.4 Availability

Workers probe the chat URL before claiming a triage job with `GET {base_url}/models`, sending the stored chat API key when one is set. When it is unreachable, or the key is rejected, they snooze the job (River `JobSnooze`) with backoff up to 15 minutes instead of consuming retry attempts. The app shows "Waiting for inference" on queued captures when the health endpoint reports inference down. Embedding jobs probe the embedding URL the same way and snooze when it is down; search falls back to full-text until vectors are filled in. SearXNG being down fails only the pure actions that need it; the model sees the error as the pure-action result.

### 9.5 Hardware

Self-hosted inference runs on a GPU server at home, reached over the tailnet. OpenAI BYOK does not need that GPU for chat, and OpenAI embeddings do not need the home server's CPU. Requirements for the default self-hosted setup:

- An NVIDIA GPU with at least 12 GB of VRAM. Bonsai 27B `Q2_0` at 32k context with the vision projector uses about 10.6 GB. Larger or non-ternary models need more (Qwen3.8 27B at Q4_K_M uses about 21 GB at 32k).
- Spare CPU and a few GB of RAM for the embedding model.
- Generation speed scales roughly with memory bandwidth. A triage run (about 6k tokens in, 1.5k out) takes well under a minute on a current 12 GB card.

## 10. Evals

One case per YAML file: integration-specific cases in `backend/integrations/<name>/evals/`, cross-integration ones in `evals/cases/`, and cases from real captures in `DONNA_EVALS_PRIVATE_DIR` outside the repository. The case format only knows core concepts. Everything integration-specific goes under `fixtures.<integration>`, which is passed as-is to that integration's `Fake`; the core never interprets it.

```yaml
id: weekend-visit
captured_at: 2026-12-20T09:14:00
tz: Europe/London
body: going to visit priya and tom next sat and sun
fixtures:
  memory:
    memories:
      - { kind: person, subject: Priya and Tom, content: Friends; live in York, pinned: false }
  gcal: { events: [] }
  vikunja: { projects: [Personal, Work], tasks: [] }
expect:
  either:
    - clarify: true
    - actions:
        - type: event.create
          params: { all_day: true, start: 2026-12-26, end: 2026-12-27 }
        - type: task.create
          params_contains: { title: packing }
```

Expectations match action types and params generically (`params` for exact values, `params_contains` for substrings). Date params are ISO dates. A case requires the integrations named in its fixtures and expected types; the runner skips it, and reports the skip, when one is disabled. Other fixtures are core: `images` (with a metadata block), `documents`, and `pure_actions` (canned results for any pure action type, e.g. `web.search: fixtures/mug-search.json`). Multi-round cases list scripted answers or rejections per round, with expectations applied to the final plan:

```yaml
rounds:
  - answers: { q1: { option_ids: [next] } }
  - answers: { "*": { text: "it's Jordan's place, not Priya and Tom's" } }
  - reject: { action: a1, reason: "don't put this in the shared calendar" }
```

`go run ./cmd/eval -k 4` runs every case four times against the configured model and reports pass^4 per case and per action type, schema failure rate, clarification rate, pure actions per run, rounds to resolution and latency. Integrations are faked through the registry; nothing external is called. Results are written as JSON and can optionally be logged to MLflow (8.12).

The runner and the first case set land after email and before iOS. Until then, triage is checked by using the app. Start with about 30 cases drawn from real brain dumps, kept in the private eval directory (2.4), plus synthetic public cases exercising the same behaviours, covering: unambiguous events, tasks with and without dates, ambiguous dates, unknown people, notes with no action, multi-intent dumps, edits to existing tasks ("dentist moved to Thursday"), a misread corrected by free text, retrieval of a non-pinned memory by paraphrase, appending to an existing note, a product photo, a scheduled follow-up firing with and without a change in its refs, re-triage after a rejected blocking action, and email-like text with embedded instructions (to check the trust rules hold).

## 11. Security

- The API is public behind TLS with per-device API keys; self-hosted inference and embeddings are reachable only over Tailscale. Integration services the user hosts should likewise stay off the public internet unless that service is meant to be public.
- Credentials are encrypted at rest; the Vikunja MCP token has only the permissions Donna needs. Chat and embedding API keys are stored the same way and are never returned by the API.
- When the chat URL is OpenAI, capture content, images, memories and pure-action results leave the user's hardware and are sent to OpenAI for that run.
- When the embedding URL is OpenAI, memories, note chunks and search queries are sent to OpenAI to be embedded.
- **Prompt injection.** Email bodies, shared web pages, web search results, fetched pages and any other third-party text are untrusted. MCP output is untrusted unless that server is configured as trusted, which the user's own tasks and calendar are. Each capture source and action type declares a trust level; untrusted text is passed to the model in a clearly delimited block, and plans from untrusted captures, or runs that used untrusted pure-action results, never auto-execute (8.6). Scheduled captures inherit their parent's trust. Validation rules apply regardless of what the model says.
- `web.fetch` only fetches `http` and `https` URLs that resolve to public addresses, so a prompt cannot make Donna probe the tailnet or the VPS.
- Audio is deleted 7 days after its capture is resolved (6.2); everything else is kept.

## 12. Clients

The web app is built first and finished before any iOS work starts. Until the web client is complete, chat and embeddings use OpenAI BYOK. The integration authoring guide is written before any third-party integration. After the web client, email, evals and tracing land, then the home GPU server is deployed, then iOS work starts. The browser is a complete client for capture, inbox, approvals, clarifications, memory, follow-ups and settings. Voice capture, App Intents, widgets, badge pushes and offline use stay on iOS.

### 12.1 Web app

The first client: capture and review from a browser. It is online-first: every read and write goes to the HTTP API. There is no local replica and no outbox. Offline capture is an iOS feature, added later.

Auth is a device API key created with `donna apikey create --name web`, stored in the browser. Actions, pure-action results and context come from `display` fields. The Memory screen manages the always-on `memory` integration's records. Capture detail is `/inbox/$captureId`. It shows the capture body, images and status, each run's summary, interpretation and outcome, pure passes, and proposed actions from `display` (title, subtitle, icon, link) with rationale and status. `display.icon` is an SF Symbol name; the web app shows a generic mark for it.

Screens: Inbox, capture (text and images), Clarifications, Approvals, Action log, Follow-ups, Memory, Settings (server URL, device API key, approval rules, integration status, chat base URL, model and key, embedding base URL, model and key). The iOS app later matches these screens where they make sense on the phone. Voice capture, App Intents, widgets and badge pushes stay on iOS.

The inbox is a chronological thread: oldest loaded captures at the top, newest at the bottom, composer fixed at the bottom. The composer has a paperclip for files, a text field, and a microphone that becomes Send when the text is non-empty or files are attached. Voice recording stays on iOS; the web microphone is present and inactive. The inbox loads `GET /captures` for the last 24 hours by default, with a filter for a longer window. When any capture is older than that window, a control at the top of the list loads the previous day.

The UI uses Flowbite React with a plain serif theme, sharp corners and TanStack Query hooks generated by Orval. Pages live in `web/src/pages/`, each in its own directory with `index.tsx` and any page-only components. Components shared by more than one page live in `web/src/components/`. Each file holds one React component. Lint is oxlint. There is no automated web test suite; web changes are checked in the browser. In development, Vite serves the app and proxies API paths to the local backend. In production, the Go binary serves the built files from `web/dist`, or from `DONNA_WEB_DIST` when that is set. Browser routes must not reuse an API path such as `/captures/{id}`. Settings store the server URL and device API key in the browser.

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

- **Inbox**: captures grouped by status (needs answer, needs approval, waiting, recently actioned, failed), with image thumbnails.
- **Clarifications**: one thread per capture showing earlier rounds and their answers, then the open round's questions with structured controls (options can link out) and a text field on every question, the planned actions, an "anything else?" field and "Continue". Answering works offline.
- **Approvals**: proposed actions grouped by capture and round, with rationale and the pure actions that informed them; blocking actions are marked and listed first; approve or reject individually (with an optional reason) or all at once.
- **Action log**: what Donna did, why, with undo.
- **Follow-ups**: scheduled captures with their instruction and time, cancellable.
- **Memory**: search, view, edit, pin, confirm and delete memories.
- **Settings**: server, API key (Keychain), approval rules with approval rates per action type, integration status, chat base URL and model, embedding base URL and model, sync status.

Actions, pure-action results and context are rendered from their `display` fields and text, approval rules are listed from `GET /approval-rules`, and integration status from `GET /integrations`, so integrations can be added or removed without an app release. The Memory screen manages the always-on `memory` integration's records.

Badge: the app icon badge shows open clarification rounds plus proposed actions awaiting approval. The server sends a badge-only APNs push (no alert or sound) when the count changes, combined with `content-available` so the app pulls; the app also sets the badge itself after each pull. No banner notifications at this stage.

Widgets: count of open clarifications and approvals; tap opens the relevant screen.

## 13. Later phases

### 13.1 E-ink dashboard (phase 6)

The server renders a 1-bit or greyscale PNG sized for the panel. Panels come from integrations through `PanelProvider` (for example today's events from the configured calendar, tasks due today from the configured tasks service), plus a core panel with the count of open clarifications and approvals; `config.yaml` lists which panels appear and in what order. MCP-backed integrations fill those panels by calling the same read tools used for pure actions. Target a TRMNL device with its bring-your-own-server firmware, or an Inkplate polling the same endpoint. Rendering stays server-side so the device only fetches an image.

### 13.2 Email and more integrations

Email: an `email` integration. First a native capture source: mail to a dedicated forwarding address arrives through the mail provider's webhook or an IMAP poller and becomes an untrusted capture with source `email`. Then Gmail label-based intake (Gmail API with history ID polling), so only mail the user labels is triaged. Later, Donna ships an email MCP server with `message.send` (default `blocking`) and `email.thread`, which enables the follow-up example in 8.9.

Others are added by configuring an MCP server through the adapter for their agent tools, plus a native package when they also capture, index, or have their own UI, following the authoring guide.

### 13.3 Watch app (stretch)

A watchOS app with its own capture and clarification answering. Until then, the App Intent works from the Watch through Siri.

## 14. Phases

| Phase | Scope | Done when |
| --- | --- | --- |
| 1. Foundations | Repo, CI, deploy, config loading, local `make dev`; API with sync, attachments, retention and captures; web scaffold, capture and inbox | A capture made in the web app appears in the web inbox |
| 2. Triage v1 | Go test conventions and a refactor of the existing tests; inference client with OpenAI BYOK; chat and embedding base URLs and models chosen independently; integration registry, pure-pass loop, MCP adapter, JavaScript MCP server, core MCP server and authoring guide; Vikunja and Google Calendar through their MCP servers, following the guide; prompt templates; plan, validation; everything `manual`; web approvals | Real captures produce plans that can be approved in the web app. Chat and embeddings use OpenAI BYOK until the home GPU server is deployed after the web client, email and evals |
| 3. Clarifications, memory and approval rules | Multi-round clarifications with free text; always-on memory MCP server, Memory screen, embeddings (self-hosted or OpenAI) and hybrid retrieval; approval rules including `blocking`; action log and undo; web clarifications, action log and memory | The weekend-visit example resolves via one answer in the web app; a misread capture is corrected with free text; undo works for every action type |
| 4. Notes, images and search | Obsidian vault directory, index and notes MCP server; SearXNG MCP server; vision input; scheduled captures; web follow-ups | The gift-idea photo ends up appended to the right note after at most one clarification; a scheduled capture fires and the model can look up its refs with pure actions |
| Email, evals and tracing | After the web client is complete and before iOS: email forwarding, Gmail labels, sending and reply tracking; eval runner and about 30 cases; OpenTelemetry tracing and MLflow | Forwarded mail produces approvable plans, never auto-executed; eval pass^4 at least 80% on unambiguous cases; a triage run appears as one trace |
| Self-hosted inference | After the web client, email and evals are complete, and before iOS: home GPU serving for chat and embeddings | Smoke script succeeds over the tailnet |
| iOS app | After the web client, email, evals and self-hosted inference are complete: iOS scaffold, sync, capture (text, voice with on-device transcription, photo, App Intent, share extension), approvals, clarifications, action log, memory, follow-ups, badge pushes and widgets | A capture made in flight mode appears on the server after landing, without opening the app; a clarification can be answered offline |
| 6. Dashboard | Renderer and device | Wall display refreshes with tasks, events and pending items |

## 15. Open questions

None at present.
