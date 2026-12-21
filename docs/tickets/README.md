# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client and is finished before any iOS ticket starts. Chat and embeddings use OpenAI BYOK through phases 2 to 4. After the web screens in those phases are `done`, tickets 039 to 043 add the integration authoring guide, email, and MLflow; ticket 044 then deploys the home GPU server; iOS work starts after that.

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
| 015 | [Date table and prompt templates](015-date-table-and-prompt-templates.md) | 001, 012 | todo |
| 016 | [Triage pipeline](016-triage-pipeline.md) | 003, 011, 013, 014, 015 | todo |
| 017 | [Action execution and undo](017-action-execution-and-undo.md) | 016 | todo |
| 018 | [MCP adapter](018-mcp-adapter.md) | 014 | todo |
| 019 | [Vikunja via MCP](019-vikunja-mcp.md) | 018 | todo |
| 020 | [Google Calendar via MCP](020-google-calendar-mcp.md) | 018 | todo |
| 021 | [Eval runner](021-eval-runner.md) | 016 | todo |
| 022 | [Eval cases](022-eval-cases.md) | 013, 019, 020, 021 | todo |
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

## Integrations and email

Starts after the web client is complete, and before self-hosted inference and iOS.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 039 | [Integration authoring guide and scaffold](039-integration-authoring-guide.md) | 021, 034, 035 | todo |
| 040 | [Email forwarding intake](040-email-forwarding-intake.md) | 026, 039 | todo |
| 041 | [Gmail label intake](041-gmail-label-intake.md) | 020, 040 | todo |
| 042 | [Email sending and reply tracking](042-email-send-and-reply-tracking.md) | 037, 041 | todo |
| 043 | [OpenTelemetry tracing and MLflow](043-tracing-and-mlflow.md) | 021, 022 | todo |

## Self-hosted inference

Starts after the web client, the authoring guide and email are complete, and before any iOS ticket.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 044 | [Inference server deployment](044-inference-server-deployment.md) | 022, 025, 027, 030, 038, 042 | todo |

## iOS app

Starts only after the web client is complete, email is done, and 044 is `done`.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 045 | [iOS project scaffold](045-ios-project-scaffold.md) | 044 | todo |
| 046 | [iOS sync engine](046-ios-sync-engine.md) | 005, 006, 045 | todo |
| 047 | [iOS text capture and inbox](047-ios-text-capture-and-inbox.md) | 046 | todo |
| 048 | [iOS voice capture and App Intent](048-ios-voice-capture-and-app-intent.md) | 047 | todo |
| 049 | [iOS photo capture and share extension](049-ios-photo-capture-and-share-extension.md) | 047 | todo |
| 050 | [iOS capture detail and approvals](050-ios-capture-detail-and-approvals.md) | 047, 017, 023 | todo |
| 051 | [iOS clarifications](051-ios-clarifications.md) | 050, 024, 025 | todo |
| 052 | [iOS action log, undo and approval settings](052-ios-action-log-and-approval-settings.md) | 050, 026, 027, 013 | todo |
| 053 | [iOS memory](053-ios-memory.md) | 047, 028, 030 | todo |
| 054 | [Badge pushes and widgets](054-badge-push-and-widgets.md) | 024, 026, 047 | todo |
| 055 | [iOS follow-ups](055-ios-follow-ups.md) | 047, 037, 038 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 056 | [E-ink dashboard](056-e-ink-dashboard.md) | 019, 020 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 057 | [Server-side transcription](057-server-side-transcription.md) | 006, 044 | todo |
| 058 | [Watch app](058-watch-app.md) | 048, 051 | todo |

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
