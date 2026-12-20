# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

Statuses: `todo`, `in progress`, `done`, `blocked` (say why in the ticket).

## Phase 1: Foundations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 001 | [Backend scaffold and configuration](001-backend-scaffold-and-config.md) | | done |
| 002 | [Database, migrations and job queue](002-database-migrations-and-job-queue.md) | 001 | done |
| 003 | [Device auth and capture service](003-device-auth-and-capture-service.md) | 002 | done |
| 004 | [Local Makefile and tmux](004-local-makefile-and-tmux.md) | 003 | done |
| 005 | [Sync push and pull](005-sync-push-pull.md) | 003 | done |
| 006 | [Attachments and retention](006-attachments-and-retention.md) | 005 | todo |
| 007 | [CI and releases](007-ci-and-releases.md) | 002 | todo |
| 008 | [VPS deployment and Vikunja](008-vps-deployment.md) | 007 | todo |
| 009 | [iOS project scaffold](009-ios-project-scaffold.md) | 003 | todo |
| 010 | [iOS sync engine](010-ios-sync-engine.md) | 005, 006, 009 | todo |
| 011 | [iOS text capture and inbox](011-ios-text-capture-and-inbox.md) | 010 | todo |
| 012 | [iOS voice capture and App Intent](012-ios-voice-capture-and-app-intent.md) | 011 | todo |
| 013 | [iOS photo capture and share extension](013-ios-photo-capture-and-share-extension.md) | 011 | todo |
| 014 | [Web project scaffold](014-web-project-scaffold.md) | 003, 004 | todo |
| 015 | [Web text capture and inbox](015-web-text-capture-and-inbox.md) | 005, 006, 014 | todo |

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
| 027 | [iOS capture detail and approvals](027-ios-capture-detail-and-approvals.md) | 011, 021 | todo |
| 028 | [Web capture detail and approvals](028-web-capture-detail-and-approvals.md) | 015, 021 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 029 | [Clarification rounds](029-clarification-rounds.md) | 020 | todo |
| 030 | [iOS clarifications](030-ios-clarifications.md) | 027, 029 | todo |
| 031 | [Web clarifications](031-web-clarifications.md) | 028, 029 | todo |
| 032 | [Approval rules](032-approval-rules.md) | 021, 029 | todo |
| 033 | [iOS action log, undo and approval settings](033-ios-action-log-and-approval-settings.md) | 027, 032 | todo |
| 034 | [Web action log, undo and approval settings](034-web-action-log-and-approval-settings.md) | 028, 032 | todo |
| 035 | [Memory store and retrieval](035-memory-store-and-retrieval.md) | 020 | todo |
| 036 | [Embeddings and hybrid search](036-embeddings-and-hybrid-search.md) | 016, 035 | todo |
| 037 | [iOS memory](037-ios-memory.md) | 011, 035 | todo |
| 038 | [Web memory](038-web-memory.md) | 015, 035 | todo |
| 039 | [Badge pushes and widgets](039-badge-push-and-widgets.md) | 029, 032, 011 | todo |

## Phase 4: Notes, images and lookups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 040 | [Lookup passes](040-lookup-passes.md) | 020 | todo |
| 041 | [Document index](041-document-index.md) | 036, 040 | todo |
| 042 | [Obsidian vault mirror and access rules](042-obsidian-vault-mirror-and-access.md) | 008, 018 | todo |
| 043 | [Obsidian integration](043-obsidian-integration.md) | 021, 041, 042 | todo |
| 044 | [Web search integration](044-web-search-integration.md) | 040 | todo |
| 045 | [Vision input](045-vision-input.md) | 006, 020 | todo |
| 046 | [Scheduled captures](046-scheduled-captures.md) | 021, 032 | todo |
| 047 | [iOS follow-ups](047-ios-follow-ups.md) | 011, 046 | todo |
| 048 | [Web follow-ups](048-web-follow-ups.md) | 015, 046 | todo |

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
| 057 | [Watch app](057-watch-app.md) | 012, 030 | todo |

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
