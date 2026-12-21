# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client and is finished before any iOS ticket starts. Chat and embeddings use OpenAI BYOK through phases 2 to 4. After the web screens in those phases are `done`, ticket 039 deploys the home GPU server; iOS work starts after that.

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
| 014 | [Integration registry and credentials](014-integration-registry.md) | 002, 012 | todo |
| 015 | [Date table and prompt templates](015-date-table-and-prompt-templates.md) | 001, 012 | todo |
| 016 | [Triage pipeline](016-triage-pipeline.md) | 003, 011, 013, 014, 015 | todo |
| 017 | [Action execution and undo](017-action-execution-and-undo.md) | 016 | todo |
| 018 | [Vikunja: tasks](018-vikunja-tasks.md) | 014 | todo |
| 019 | [Vikunja: projects, labels and comments](019-vikunja-projects-labels-comments.md) | 018 | todo |
| 020 | [Google Calendar](020-google-calendar.md) | 014 | todo |
| 021 | [Eval runner](021-eval-runner.md) | 016 | todo |
| 022 | [Eval cases](022-eval-cases.md) | 013, 018, 020, 021 | todo |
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

## Self-hosted inference

Starts after the web client is complete, and before any iOS ticket.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 039 | [Inference server deployment](039-inference-server-deployment.md) | 022, 025, 027, 030, 038 | todo |

## iOS app

Starts only after the web client is complete and 039 is `done`.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 040 | [iOS project scaffold](040-ios-project-scaffold.md) | 039 | todo |
| 041 | [iOS sync engine](041-ios-sync-engine.md) | 005, 006, 040 | todo |
| 042 | [iOS text capture and inbox](042-ios-text-capture-and-inbox.md) | 041 | todo |
| 043 | [iOS voice capture and App Intent](043-ios-voice-capture-and-app-intent.md) | 042 | todo |
| 044 | [iOS photo capture and share extension](044-ios-photo-capture-and-share-extension.md) | 042 | todo |
| 045 | [iOS capture detail and approvals](045-ios-capture-detail-and-approvals.md) | 042, 017, 023 | todo |
| 046 | [iOS clarifications](046-ios-clarifications.md) | 045, 024, 025 | todo |
| 047 | [iOS action log, undo and approval settings](047-ios-action-log-and-approval-settings.md) | 045, 026, 027, 013 | todo |
| 048 | [iOS memory](048-ios-memory.md) | 042, 028, 030 | todo |
| 049 | [Badge pushes and widgets](049-badge-push-and-widgets.md) | 024, 026, 042 | todo |
| 050 | [iOS follow-ups](050-ios-follow-ups.md) | 042, 037, 038 | todo |

## Phase 5: Email

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 051 | [Email forwarding intake](051-email-forwarding-intake.md) | 014, 026 | todo |
| 052 | [Gmail label intake](052-gmail-label-intake.md) | 051 | todo |
| 053 | [Email sending and reply tracking](053-email-send-and-reply-tracking.md) | 037, 052 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 054 | [E-ink dashboard](054-e-ink-dashboard.md) | 018, 020 | todo |

## Phase 7: Integrations

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 055 | [Integration authoring guide and scaffold](055-integration-authoring-guide.md) | 019, 020, 021 | todo |
| 056 | [MCP adapter](056-mcp-adapter.md) | 031, 055 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 057 | [OpenTelemetry tracing and MLflow](057-tracing-and-mlflow.md) | 016, 021 | todo |
| 058 | [Server-side transcription](058-server-side-transcription.md) | 006, 039 | todo |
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
