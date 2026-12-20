# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client. Within each phase, web tickets come before the matching iOS tickets, and iOS work waits until that web work is `done`.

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
| 008 | [Web project scaffold](008-web-project-scaffold.md) | 003, 004 | todo |
| 009 | [Web text capture and inbox](009-web-text-capture-and-inbox.md) | 005, 006, 008 | todo |
| 010 | [VPS deployment and Vikunja](010-vps-deployment.md) | 007 | todo |
| 011 | [iOS project scaffold](011-ios-project-scaffold.md) | 009 | todo |
| 012 | [iOS sync engine](012-ios-sync-engine.md) | 005, 006, 011 | todo |
| 013 | [iOS text capture and inbox](013-ios-text-capture-and-inbox.md) | 012 | todo |
| 014 | [iOS voice capture and App Intent](014-ios-voice-capture-and-app-intent.md) | 013 | todo |
| 015 | [iOS photo capture and share extension](015-ios-photo-capture-and-share-extension.md) | 013 | todo |

## Phase 2: Triage v1

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 016 | [Inference client](016-inference-client.md) | 001 | todo |
| 017 | [Inference server deployment](017-inference-server-deployment.md) | | todo |
| 018 | [Integration registry and credentials](018-integration-registry.md) | 002 | todo |
| 019 | [Date table and prompt templates](019-date-table-and-prompt-templates.md) | 001 | todo |
| 020 | [Triage pipeline](020-triage-pipeline.md) | 003, 016, 018, 019 | todo |
| 021 | [Action execution and undo](021-action-execution-and-undo.md) | 020 | todo |
| 022 | [Vikunja: tasks](022-vikunja-tasks.md) | 018 | todo |
| 023 | [Vikunja: projects, labels and comments](023-vikunja-projects-labels-comments.md) | 022 | todo |
| 024 | [Google Calendar](024-google-calendar.md) | 018 | todo |
| 025 | [Eval runner](025-eval-runner.md) | 020 | todo |
| 026 | [Eval cases and model comparison](026-eval-cases-and-model-comparison.md) | 017, 022, 024, 025 | todo |
| 027 | [Web capture detail and approvals](027-web-capture-detail-and-approvals.md) | 009, 021 | todo |
| 028 | [iOS capture detail and approvals](028-ios-capture-detail-and-approvals.md) | 013, 021, 027 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 029 | [Clarification rounds](029-clarification-rounds.md) | 020 | todo |
| 030 | [Web clarifications](030-web-clarifications.md) | 027, 029 | todo |
| 031 | [iOS clarifications](031-ios-clarifications.md) | 028, 029, 030 | todo |
| 032 | [Approval rules](032-approval-rules.md) | 021, 029 | todo |
| 033 | [Web action log, undo and approval settings](033-web-action-log-and-approval-settings.md) | 027, 032 | todo |
| 034 | [iOS action log, undo and approval settings](034-ios-action-log-and-approval-settings.md) | 028, 032, 033 | todo |
| 035 | [Memory store and retrieval](035-memory-store-and-retrieval.md) | 020 | todo |
| 036 | [Embeddings and hybrid search](036-embeddings-and-hybrid-search.md) | 016, 035 | todo |
| 037 | [Web memory](037-web-memory.md) | 009, 035 | todo |
| 038 | [iOS memory](038-ios-memory.md) | 013, 035, 037 | todo |
| 039 | [Badge pushes and widgets](039-badge-push-and-widgets.md) | 029, 032, 013 | todo |

## Phase 4: Notes, images and lookups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 040 | [Lookup passes](040-lookup-passes.md) | 020 | todo |
| 041 | [Document index](041-document-index.md) | 036, 040 | todo |
| 042 | [Obsidian vault mirror and access rules](042-obsidian-vault-mirror-and-access.md) | 010, 018 | todo |
| 043 | [Obsidian integration](043-obsidian-integration.md) | 021, 041, 042 | todo |
| 044 | [Web search integration](044-web-search-integration.md) | 040 | todo |
| 045 | [Vision input](045-vision-input.md) | 006, 020 | todo |
| 046 | [Scheduled captures](046-scheduled-captures.md) | 021, 032 | todo |
| 047 | [Web follow-ups](047-web-follow-ups.md) | 009, 046 | todo |
| 048 | [iOS follow-ups](048-ios-follow-ups.md) | 013, 046, 047 | todo |

## Phase 5: Email

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 049 | [Email forwarding intake](049-email-forwarding-intake.md) | 018, 032 | todo |
| 050 | [Gmail label intake](050-gmail-label-intake.md) | 049 | todo |
| 051 | [Email sending and reply tracking](051-email-send-and-reply-tracking.md) | 046, 050 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 052 | [E-ink dashboard](052-e-ink-dashboard.md) | 022, 024 | todo |

## Phase 7: Integrations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 053 | [Integration authoring guide and scaffold](053-integration-authoring-guide.md) | 023, 024, 025 | todo |
| 054 | [MCP adapter](054-mcp-adapter.md) | 040, 053 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 055 | [OpenTelemetry tracing and MLflow](055-tracing-and-mlflow.md) | 020, 025 | todo |
| 056 | [Server-side transcription](056-server-side-transcription.md) | 006, 017 | todo |
| 057 | [Watch app](057-watch-app.md) | 014, 031 | todo |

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
