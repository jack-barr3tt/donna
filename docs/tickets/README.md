# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client and is finished before any iOS ticket starts. Chat and embeddings use OpenAI BYOK through phases 2 to 4. Ticket 021 writes the integration authoring guide before any third-party integration. After the web screens in phases 2 to 4 are `done`, tickets 034 to 039 add email, evals, and MLflow; ticket 040 then deploys the home GPU server; iOS work starts after that.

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

## Phase 2: Triage v1

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 011 | [Inference client](011-inference-client.md) | 001 | done |
| 012 | [Go test improvements](012-go-test-improvements.md) | 011 | done |
| 013 | [Web inference settings and OpenAI BYOK](013-web-inference-settings.md) | 008, 011, 012 | done |
| 014 | [Integration registry and credentials](014-integration-registry.md) | 002, 012 | done |
| 015 | [Prompt templates](015-prompt-templates.md) | 001, 012 | done |
| 016 | [Triage pipeline](016-triage-pipeline.md) | 003, 011, 013, 014, 015 | done |
| 017 | [Web capture detail](017-web-capture-detail.md) | 009, 016 | done |
| 018 | [Action execution, undo and web approvals](018-action-execution-undo-and-web-approvals.md) | 016, 017 | todo |
| 019 | [Pure actions](019-pure-actions.md) | 014, 016, 017 | todo |
| 020 | [MCP adapter](020-mcp-adapter.md) | 014, 019 | todo |
| 055 | [JavaScript MCP server](055-javascript-mcp-server.md) | 016, 017, 020 | todo |
| 021 | [Integration authoring guide and scaffold](021-integration-authoring-guide.md) | 014, 019, 020 | todo |
| 022 | [Vikunja via MCP](022-vikunja-mcp.md) | 020, 021 | todo |
| 023 | [Google Calendar via MCP](023-google-calendar-mcp.md) | 020, 021 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 024 | [Clarifications](024-clarifications.md) | 016, 017, 019 | todo |
| 025 | [Approval rules, action log and settings](025-approval-rules-action-log-and-settings.md) | 018, 024 | todo |
| 026 | [Memory](026-memory.md) | 009, 016, 019, 020, 021 | todo |
| 027 | [Embeddings and hybrid search](027-embeddings-and-hybrid-search.md) | 011, 026 | todo |

## Phase 4: Notes, images and search

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 028 | [Document index](028-document-index.md) | 019, 020, 027 | todo |
| 029 | [Obsidian vault mirror and access rules](029-obsidian-vault-mirror-and-access.md) | 010, 014 | todo |
| 030 | [Obsidian integration](030-obsidian-integration.md) | 018, 021, 028, 029 | todo |
| 031 | [Web search integration](031-web-search-integration.md) | 019, 020, 021 | todo |
| 032 | [Vision input](032-vision-input.md) | 006, 016, 019 | todo |
| 033 | [Scheduled captures and web follow-ups](033-scheduled-captures-and-web-follow-ups.md) | 009, 017, 018, 019, 020, 025 | todo |

## Email, evals and tracing

Starts after the web client is complete, and before self-hosted inference and iOS.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 034 | [Email forwarding intake](034-email-forwarding-intake.md) | 021, 025 | todo |
| 035 | [Gmail label intake](035-gmail-label-intake.md) | 021, 023, 034 | todo |
| 036 | [Email sending and reply tracking](036-email-send-and-reply-tracking.md) | 021, 033, 035 | todo |
| 037 | [Eval runner](037-eval-runner.md) | 016, 019, 024, 025, 026, 030, 031, 032, 033, 036 | todo |
| 038 | [Eval cases](038-eval-cases.md) | 013, 022, 023, 024, 025, 026, 027, 030, 031, 032, 033, 034, 036, 037, 055 | todo |
| 039 | [OpenTelemetry tracing and MLflow](039-tracing-and-mlflow.md) | 037, 038 | todo |

## Self-hosted inference

Starts after the web client, email and evals are complete, and before any iOS ticket.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 040 | [Inference server deployment](040-inference-server-deployment.md) | 024, 025, 026, 033, 036, 038 | todo |

## iOS app

Starts only after the web client is complete, email and evals are done, and 040 is `done`.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 041 | [iOS project scaffold](041-ios-project-scaffold.md) | 040 | todo |
| 042 | [iOS sync engine](042-ios-sync-engine.md) | 005, 006, 041 | todo |
| 043 | [iOS text capture and inbox](043-ios-text-capture-and-inbox.md) | 042 | todo |
| 044 | [iOS voice capture and App Intent](044-ios-voice-capture-and-app-intent.md) | 043 | todo |
| 045 | [iOS photo capture and share extension](045-ios-photo-capture-and-share-extension.md) | 043 | todo |
| 046 | [iOS capture detail and approvals](046-ios-capture-detail-and-approvals.md) | 043, 017, 018 | todo |
| 047 | [iOS clarifications](047-ios-clarifications.md) | 046, 024 | todo |
| 048 | [iOS action log, undo and approval settings](048-ios-action-log-and-approval-settings.md) | 046, 025, 013 | todo |
| 049 | [iOS memory](049-ios-memory.md) | 043, 026 | todo |
| 050 | [Badge pushes and widgets](050-badge-push-and-widgets.md) | 024, 025, 043 | todo |
| 051 | [iOS follow-ups](051-ios-follow-ups.md) | 043, 033 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 052 | [E-ink dashboard](052-e-ink-dashboard.md) | 022, 023 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 053 | [Server-side transcription](053-server-side-transcription.md) | 006, 040 | todo |
| 054 | [Watch app](054-watch-app.md) | 044, 047 | todo |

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
