# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client and is finished before any iOS ticket starts. Chat and embeddings use OpenAI BYOK through phases 2 to 5. After the web screens in phases 2 to 5 are `done`, tickets 037 to 040 add known MCP templates, evals and tracing; ticket 041 then deploys the home GPU server; iOS work starts after that.

Tickets 011 to 017 were built before the components in spec §3.2 were defined. Ticket 018 reshapes that code, and later tickets build on 018 rather than on their descriptions.

Tickets 023 and 024 replace device API keys with account login. Tickets 025 to 027 move external MCP servers from config to a Settings wizard. Ticket 028 adds the robot API. Later tickets that add one of Donna's own servers follow spec §8.4.

Statuses: `todo`, `in progress`, `done`, `blocked` (say why in the ticket).

## Phase 1: Foundations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 001 | [Backend scaffold and configuration](001-backend-scaffold-and-config.md) | | done |
| 002 | [Database, migrations and job queue](002-database-migrations-and-job-queue.md) | 001 | done |
| 003 | [Device auth and capture service](003-device-auth-and-capture-service.md) | 002 | done |
| 004 | [Local Makefile and tmux](004-local-makefile-and-tmux.md) | 003 | done |
| 005 | [Sync push and pull](005-sync-push-pull.md) | 003 | done |
| 006 | [Attachments and retention](006-attachments-and-retention.md) | 005 | done |
| 007 | [CI and releases](007-ci-and-releases.md) | 002 | done |
| 008 | [Web project scaffold](008-web-project-scaffold.md) | 003, 004 | done |
| 009 | [Web text capture and inbox](009-web-text-capture-and-inbox.md) | 005, 006, 008 | done |
| 010 | [VPS deployment](010-vps-deployment.md) | 007 | done |

## Phase 2: Agent loop

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 011 | [Inference client](011-inference-client.md) | 001 | done |
| 012 | [Go test improvements](012-go-test-improvements.md) | 011 | done |
| 013 | [Web inference settings and OpenAI BYOK](013-web-inference-settings.md) | 008, 011, 012 | done |
| 014 | [Integration registry and credentials](014-integration-registry.md) | 002, 012 | done |
| 015 | [Prompt templates](015-prompt-templates.md) | 001, 012 | done |
| 016 | [Triage pipeline](016-triage-pipeline.md) | 003, 011, 014, 015, 013 | done |
| 017 | [Web capture detail](017-web-capture-detail.md) | 009, 016 | done |
| 018 | [Component boundaries](018-component-boundaries.md) | 016, 017 | done |
| 019 | [Tool catalogue and MCP client](019-tool-catalogue-and-mcp-client.md) | 018 | done |
| 020 | [Agent loop](020-agent-loop.md) | 019 | done |
| 021 | [Plan approval and execution](021-plan-approval-and-execution.md) | 020 | done |
| 022 | [Clarifications](022-clarifications.md) | 021 | done |

## Phase 3: Account, tools and intake

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 023 | [Account auth](023-account-auth.md) | 022 | done |
| 024 | [Web login](024-web-login.md) | 023 | done |
| 025 | [External tool servers in the database](025-tool-server-store.md) | 023 | done |
| 026 | [MCP OAuth](026-mcp-oauth.md) | 025 | done |
| 027 | [MCP setup wizard](027-mcp-setup-wizard.md) | 024, 026 | todo |
| 028 | [Robot API](028-robot-api.md) | 027 | todo |

## Phase 4: Memory

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 029 | [Donna Memory](029-memory.md) | 022 | todo |
| 030 | [Embeddings and hybrid search](030-embeddings-and-hybrid-search.md) | 011, 029 | todo |

## Phase 5: JavaScript, notes, web, images, approval rules and follow-ups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 031 | [JavaScript server](031-javascript-server.md) | 022 | todo |
| 032 | [Notes server](032-notes-server.md) | 030 | todo |
| 033 | [Web server](033-web-server.md) | 022 | todo |
| 034 | [Vision input](034-vision-input.md) | 006, 020 | todo |
| 035 | [Approval rules, activity and undo](035-approval-rules-activity-and-undo.md) | 022, 028, 029, 034 | todo |
| 036 | [Follow-ups](036-followups.md) | 035 | todo |

## Templates, evals and tracing

Starts after the web client is complete, and before self-hosted inference and iOS.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 037 | [Known MCP templates](037-known-mcp-templates.md) | 027 | todo |
| 038 | [Eval runner](038-eval-runner.md) | 032, 033, 034, 035, 036 | todo |
| 039 | [Eval cases](039-eval-cases.md) | 013, 030, 031, 036, 038 | todo |
| 040 | [OpenTelemetry tracing and MLflow](040-tracing-and-mlflow.md) | 038, 039 | todo |

## Self-hosted inference

Starts after the web client, evals and tracing are complete, and before any iOS ticket.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 041 | [Inference server deployment](041-inference-server-deployment.md) | 039 | todo |

## iOS app

Starts only after the web client is complete, evals and tracing are done, and 041 is `done`.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 042 | [iOS project scaffold](042-ios-project-scaffold.md) | 041 | todo |
| 043 | [iOS sync engine](043-ios-sync-engine.md) | 005, 006, 042 | todo |
| 044 | [iOS text capture and inbox](044-ios-text-capture-and-inbox.md) | 043 | todo |
| 045 | [iOS voice capture and App Intent](045-ios-voice-capture-and-app-intent.md) | 044 | todo |
| 046 | [iOS photo capture and share extension](046-ios-photo-capture-and-share-extension.md) | 044 | todo |
| 047 | [iOS capture detail and approvals](047-ios-capture-detail-and-approvals.md) | 044, 021 | todo |
| 048 | [iOS clarifications](048-ios-clarifications.md) | 047, 022 | todo |
| 049 | [iOS activity, undo and approval settings](049-ios-action-log-and-approval-settings.md) | 047, 035, 013 | todo |
| 050 | [iOS memory](050-ios-memory.md) | 044, 029 | todo |
| 051 | [Badge pushes and widgets](051-badge-push-and-widgets.md) | 022, 035, 044 | todo |
| 052 | [iOS follow-ups](052-ios-follow-ups.md) | 044, 036 | todo |

## Phase 7: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 053 | [E-ink dashboard](053-e-ink-dashboard.md) | 027 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 054 | [Server-side transcription](054-server-side-transcription.md) | 006, 041 | todo |
| 055 | [Watch app](055-watch-app.md) | 045, 048 | todo |

## Ticket format

```markdown
# NNN: Title

- **Phase:** …
- **Status:** todo
- **Depends on:** …
- **Spec:** § references

## Goal
## Scope
## Out of scope
## Acceptance criteria
## Notes
```
