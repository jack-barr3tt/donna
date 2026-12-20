# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

Statuses: `todo`, `in progress`, `done`, `blocked` (say why in the ticket).

## Phase 1: Foundations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 001 | [Backend scaffold and configuration](001-backend-scaffold-and-config.md) | | todo |
| 002 | [Database, migrations and job queue](002-database-migrations-and-job-queue.md) | 001 | todo |
| 003 | [Device auth and capture service](003-device-auth-and-capture-service.md) | 002 | todo |
| 004 | [Sync push and pull](004-sync-push-pull.md) | 003 | todo |
| 005 | [Attachments and retention](005-attachments-and-retention.md) | 004 | todo |
| 006 | [CI and releases](006-ci-and-releases.md) | 002 | todo |
| 007 | [VPS deployment and Vikunja](007-vps-deployment.md) | 006 | todo |
| 008 | [iOS project scaffold](008-ios-project-scaffold.md) | 003 | todo |
| 009 | [iOS sync engine](009-ios-sync-engine.md) | 004, 005, 008 | todo |
| 010 | [iOS text capture and inbox](010-ios-text-capture-and-inbox.md) | 009 | todo |
| 011 | [iOS voice capture and App Intent](011-ios-voice-capture-and-app-intent.md) | 010 | todo |
| 012 | [iOS photo capture and share extension](012-ios-photo-capture-and-share-extension.md) | 010 | todo |

## Phase 2: Triage v1

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 013 | [Inference client](013-inference-client.md) | 001 | todo |
| 014 | [Inference server deployment](014-inference-server-deployment.md) | | todo |
| 015 | [Integration registry and credentials](015-integration-registry.md) | 002 | todo |
| 016 | [Date table and prompt templates](016-date-table-and-prompt-templates.md) | 001 | todo |
| 017 | [Triage pipeline](017-triage-pipeline.md) | 003, 013, 015, 016 | todo |
| 018 | [Action execution and undo](018-action-execution-and-undo.md) | 017 | todo |
| 019 | [Vikunja: tasks](019-vikunja-tasks.md) | 015 | todo |
| 020 | [Vikunja: projects, labels and comments](020-vikunja-projects-labels-comments.md) | 019 | todo |
| 021 | [Google Calendar](021-google-calendar.md) | 015 | todo |
| 022 | [Eval runner](022-eval-runner.md) | 017 | todo |
| 023 | [Eval cases and model comparison](023-eval-cases-and-model-comparison.md) | 014, 019, 021, 022 | todo |
| 024 | [iOS capture detail and approvals](024-ios-capture-detail-and-approvals.md) | 010, 018 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 025 | [Clarification rounds](025-clarification-rounds.md) | 017 | todo |
| 026 | [iOS clarifications](026-ios-clarifications.md) | 024, 025 | todo |
| 027 | [Approval rules](027-approval-rules.md) | 018, 025 | todo |
| 028 | [iOS action log, undo and approval settings](028-ios-action-log-and-approval-settings.md) | 024, 027 | todo |
| 029 | [Memory store and retrieval](029-memory-store-and-retrieval.md) | 017 | todo |
| 030 | [Embeddings and hybrid search](030-embeddings-and-hybrid-search.md) | 013, 029 | todo |
| 031 | [iOS memory](031-ios-memory.md) | 010, 029 | todo |
| 032 | [Badge pushes and widgets](032-badge-push-and-widgets.md) | 025, 027, 010 | todo |

## Phase 4: Notes, images and lookups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 033 | [Lookup passes](033-lookup-passes.md) | 017 | todo |
| 034 | [Document index](034-document-index.md) | 030, 033 | todo |
| 035 | [Obsidian vault mirror and access rules](035-obsidian-vault-mirror-and-access.md) | 007, 015 | todo |
| 036 | [Obsidian integration](036-obsidian-integration.md) | 018, 034, 035 | todo |
| 037 | [Web search integration](037-web-search-integration.md) | 033 | todo |
| 038 | [Vision input](038-vision-input.md) | 005, 017 | todo |
| 039 | [Scheduled captures](039-scheduled-captures.md) | 018, 027 | todo |
| 040 | [iOS follow-ups](040-ios-follow-ups.md) | 010, 039 | todo |

## Phase 5: Email

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 041 | [Email forwarding intake](041-email-forwarding-intake.md) | 015, 027 | todo |
| 042 | [Gmail label intake](042-gmail-label-intake.md) | 041 | todo |
| 043 | [Email sending and reply tracking](043-email-send-and-reply-tracking.md) | 039, 042 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 044 | [E-ink dashboard](044-e-ink-dashboard.md) | 019, 021 | todo |

## Phase 7: Integrations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 045 | [Integration authoring guide and scaffold](045-integration-authoring-guide.md) | 020, 021, 022 | todo |
| 046 | [MCP adapter](046-mcp-adapter.md) | 033, 045 | todo |
## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 047 | [OpenTelemetry tracing and MLflow](047-tracing-and-mlflow.md) | 017, 022 | todo |
| 048 | [Server-side transcription](048-server-side-transcription.md) | 005, 014 | todo |
| 049 | [Watch app](049-watch-app.md) | 011, 026 | todo |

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
