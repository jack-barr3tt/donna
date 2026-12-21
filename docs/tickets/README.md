# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client and is finished before any iOS ticket starts. iOS work waits until the web screens in phases 1 to 4 are `done`. OpenAI BYOK for chat and for embeddings lands with the inference client so early testing can use OpenAI before the home GPU server is up.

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
| 011 | [Inference client](011-inference-client.md) | 001 | todo |
| 012 | [Web inference settings and OpenAI BYOK](012-web-inference-settings.md) | 008, 011 | todo |
| 013 | [Inference server deployment](013-inference-server-deployment.md) | | todo |
| 014 | [Integration registry and credentials](014-integration-registry.md) | 002 | todo |
| 015 | [Date table and prompt templates](015-date-table-and-prompt-templates.md) | 001 | todo |
| 016 | [Triage pipeline](016-triage-pipeline.md) | 003, 011, 012, 014, 015 | todo |
| 017 | [Action execution and undo](017-action-execution-and-undo.md) | 016 | todo |
| 018 | [Vikunja: tasks](018-vikunja-tasks.md) | 014 | todo |
| 019 | [Vikunja: projects, labels and comments](019-vikunja-projects-labels-comments.md) | 018 | todo |
| 020 | [Google Calendar](020-google-calendar.md) | 014 | todo |
| 021 | [Eval runner](021-eval-runner.md) | 016 | todo |
| 022 | [Eval cases and model comparison](022-eval-cases-and-model-comparison.md) | 012, 013, 018, 020, 021 | todo |
| 023 | [Web capture detail and approvals](023-web-capture-detail-and-approvals.md) | 009, 017 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 024 | [Clarification rounds](024-clarification-rounds.md) | 016 | todo |
| 025 | [Web clarifications](025-web-clarifications.md) | 023, 024 | todo |
| 026 | [Approval rules](026-approval-rules.md) | 017, 024 | todo |
| 027 | [Web action log, undo and approval settings](027-web-action-log-and-approval-settings.md) | 023, 026 | todo |
| 028 | [Memory store and retrieval](028-memory-store-and-retrieval.md) | 016 | todo |
| 029 | [Embeddings and hybrid search](029-embeddings-and-hybrid-search.md) | 011, 028 | todo |
| 030 | [Web memory](030-web-memory.md) | 009, 028 | todo |

## Phase 4: Notes, images and lookups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 031 | [Lookup passes](031-lookup-passes.md) | 016 | todo |
| 032 | [Document index](032-document-index.md) | 029, 031 | todo |
| 033 | [Obsidian vault mirror and access rules](033-obsidian-vault-mirror-and-access.md) | 010, 014 | todo |
| 034 | [Obsidian integration](034-obsidian-integration.md) | 017, 032, 033 | todo |
| 035 | [Web search integration](035-web-search-integration.md) | 031 | todo |
| 036 | [Vision input](036-vision-input.md) | 006, 016 | todo |
| 037 | [Scheduled captures](037-scheduled-captures.md) | 017, 026 | todo |
| 038 | [Web follow-ups](038-web-follow-ups.md) | 009, 037 | todo |

## iOS app

Starts only after the web client is complete.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 039 | [iOS project scaffold](039-ios-project-scaffold.md) | 025, 027, 030, 038 | todo |
| 040 | [iOS sync engine](040-ios-sync-engine.md) | 005, 006, 039 | todo |
| 041 | [iOS text capture and inbox](041-ios-text-capture-and-inbox.md) | 040 | todo |
| 042 | [iOS voice capture and App Intent](042-ios-voice-capture-and-app-intent.md) | 041 | todo |
| 043 | [iOS photo capture and share extension](043-ios-photo-capture-and-share-extension.md) | 041 | todo |
| 044 | [iOS capture detail and approvals](044-ios-capture-detail-and-approvals.md) | 041, 017, 023 | todo |
| 045 | [iOS clarifications](045-ios-clarifications.md) | 044, 024, 025 | todo |
| 046 | [iOS action log, undo and approval settings](046-ios-action-log-and-approval-settings.md) | 044, 026, 027, 012 | todo |
| 047 | [iOS memory](047-ios-memory.md) | 041, 028, 030 | todo |
| 048 | [Badge pushes and widgets](048-badge-push-and-widgets.md) | 024, 026, 041 | todo |
| 049 | [iOS follow-ups](049-ios-follow-ups.md) | 041, 037, 038 | todo |

## Phase 5: Email

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 050 | [Email forwarding intake](050-email-forwarding-intake.md) | 014, 026 | todo |
| 051 | [Gmail label intake](051-gmail-label-intake.md) | 050 | todo |
| 052 | [Email sending and reply tracking](052-email-send-and-reply-tracking.md) | 037, 051 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 053 | [E-ink dashboard](053-e-ink-dashboard.md) | 018, 020 | todo |

## Phase 7: Integrations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 054 | [Integration authoring guide and scaffold](054-integration-authoring-guide.md) | 019, 020, 021 | todo |
| 055 | [MCP adapter](055-mcp-adapter.md) | 031, 054 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 056 | [OpenTelemetry tracing and MLflow](056-tracing-and-mlflow.md) | 016, 021 | todo |
| 057 | [Server-side transcription](057-server-side-transcription.md) | 006, 013 | todo |
| 058 | [Watch app](058-watch-app.md) | 042, 045 | todo |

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
