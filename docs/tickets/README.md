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
| 011 | [Inference client](011-inference-client.md) | 001 | done |
| 012 | [Go test improvements](012-go-test-improvements.md) | 011 | done |
| 013 | [Web inference settings and OpenAI BYOK](013-web-inference-settings.md) | 008, 011, 012 | todo |
| 014 | [Inference server deployment](014-inference-server-deployment.md) | | todo |
| 015 | [Integration registry and credentials](015-integration-registry.md) | 002, 012 | todo |
| 016 | [Date table and prompt templates](016-date-table-and-prompt-templates.md) | 001, 012 | todo |
| 017 | [Triage pipeline](017-triage-pipeline.md) | 003, 011, 013, 015, 016 | todo |
| 018 | [Action execution and undo](018-action-execution-and-undo.md) | 017 | todo |
| 019 | [Vikunja: tasks](019-vikunja-tasks.md) | 015 | todo |
| 020 | [Vikunja: projects, labels and comments](020-vikunja-projects-labels-comments.md) | 019 | todo |
| 021 | [Google Calendar](021-google-calendar.md) | 015 | todo |
| 022 | [Eval runner](022-eval-runner.md) | 017 | todo |
| 023 | [Eval cases and model comparison](023-eval-cases-and-model-comparison.md) | 013, 014, 019, 021, 022 | todo |
| 024 | [Web capture detail and approvals](024-web-capture-detail-and-approvals.md) | 009, 018 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 025 | [Clarification rounds](025-clarification-rounds.md) | 017 | todo |
| 026 | [Web clarifications](026-web-clarifications.md) | 024, 025 | todo |
| 027 | [Approval rules](027-approval-rules.md) | 018, 025 | todo |
| 028 | [Web action log, undo and approval settings](028-web-action-log-and-approval-settings.md) | 024, 027 | todo |
| 029 | [Memory store and retrieval](029-memory-store-and-retrieval.md) | 017 | todo |
| 030 | [Embeddings and hybrid search](030-embeddings-and-hybrid-search.md) | 011, 029 | todo |
| 031 | [Web memory](031-web-memory.md) | 009, 029 | todo |

## Phase 4: Notes, images and lookups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 032 | [Lookup passes](032-lookup-passes.md) | 017 | todo |
| 033 | [Document index](033-document-index.md) | 030, 032 | todo |
| 034 | [Obsidian vault mirror and access rules](034-obsidian-vault-mirror-and-access.md) | 010, 015 | todo |
| 035 | [Obsidian integration](035-obsidian-integration.md) | 018, 033, 034 | todo |
| 036 | [Web search integration](036-web-search-integration.md) | 032 | todo |
| 037 | [Vision input](037-vision-input.md) | 006, 017 | todo |
| 038 | [Scheduled captures](038-scheduled-captures.md) | 018, 027 | todo |
| 039 | [Web follow-ups](039-web-follow-ups.md) | 009, 038 | todo |

## iOS app

Starts only after the web client is complete.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 040 | [iOS project scaffold](040-ios-project-scaffold.md) | 026, 028, 031, 039 | todo |
| 041 | [iOS sync engine](041-ios-sync-engine.md) | 005, 006, 040 | todo |
| 042 | [iOS text capture and inbox](042-ios-text-capture-and-inbox.md) | 041 | todo |
| 043 | [iOS voice capture and App Intent](043-ios-voice-capture-and-app-intent.md) | 042 | todo |
| 044 | [iOS photo capture and share extension](044-ios-photo-capture-and-share-extension.md) | 042 | todo |
| 045 | [iOS capture detail and approvals](045-ios-capture-detail-and-approvals.md) | 042, 018, 024 | todo |
| 046 | [iOS clarifications](046-ios-clarifications.md) | 045, 025, 026 | todo |
| 047 | [iOS action log, undo and approval settings](047-ios-action-log-and-approval-settings.md) | 045, 027, 028, 013 | todo |
| 048 | [iOS memory](048-ios-memory.md) | 042, 029, 031 | todo |
| 049 | [Badge pushes and widgets](049-badge-push-and-widgets.md) | 025, 027, 042 | todo |
| 050 | [iOS follow-ups](050-ios-follow-ups.md) | 042, 038, 039 | todo |

## Phase 5: Email

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 051 | [Email forwarding intake](051-email-forwarding-intake.md) | 015, 027 | todo |
| 052 | [Gmail label intake](052-gmail-label-intake.md) | 051 | todo |
| 053 | [Email sending and reply tracking](053-email-send-and-reply-tracking.md) | 038, 052 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 054 | [E-ink dashboard](054-e-ink-dashboard.md) | 019, 021 | todo |

## Phase 7: Integrations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 055 | [Integration authoring guide and scaffold](055-integration-authoring-guide.md) | 020, 021, 022 | todo |
| 056 | [MCP adapter](056-mcp-adapter.md) | 032, 055 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 057 | [OpenTelemetry tracing and MLflow](057-tracing-and-mlflow.md) | 017, 022 | todo |
| 058 | [Server-side transcription](058-server-side-transcription.md) | 006, 014 | todo |
| 059 | [Watch app](059-watch-app.md) | 043, 046 | todo |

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
