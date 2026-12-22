# Tickets

Each ticket is a self-contained task for an agent, with a testable deliverable. Follow the workflow in [`AGENTS.md`](../../AGENTS.md): start only when dependencies are `done`, keep the status here and in the ticket in step, and update the spec and other tickets when the plan changes.

The web app is the first client and is finished before any iOS ticket starts. Chat and embeddings use OpenAI BYOK through phases 2 to 4. After the web screens in those phases are `done`, tickets 040 to 044 add the integration authoring guide, email, and MLflow; ticket 045 then deploys the home GPU server; iOS work starts after that.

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
| 016 | [Triage pipeline](016-triage-pipeline.md) | 003, 011, 013, 014, 015 | todo |
| 017 | [JavaScript pure actions](017-javascript-pure-actions.md) | 014, 016 | todo |
| 018 | [Action execution and undo](018-action-execution-and-undo.md) | 016 | todo |
| 019 | [MCP adapter](019-mcp-adapter.md) | 014 | todo |
| 020 | [Vikunja via MCP](020-vikunja-mcp.md) | 019 | todo |
| 021 | [Google Calendar via MCP](021-google-calendar-mcp.md) | 019 | todo |
| 022 | [Eval runner](022-eval-runner.md) | 016, 017 | todo |
| 023 | [Eval cases](023-eval-cases.md) | 013, 020, 021, 022 | todo |
| 024 | [Web capture detail and approvals](024-web-capture-detail-and-approvals.md) | 009, 018 | todo |

## Phase 3: Clarifications, memory and approval rules

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 025 | [Clarification rounds](025-clarification-rounds.md) | 016 | todo |
| 026 | [Web clarifications](026-web-clarifications.md) | 024, 025 | todo |
| 027 | [Approval rules](027-approval-rules.md) | 018, 025 | todo |
| 028 | [Web action log, undo and approval settings](028-web-action-log-and-approval-settings.md) | 024, 027 | todo |
| 029 | [Memory store and retrieval](029-memory-store-and-retrieval.md) | 016 | todo |
| 030 | [Embeddings and hybrid search](030-embeddings-and-hybrid-search.md) | 011, 029 | todo |
| 031 | [Web memory](031-web-memory.md) | 009, 029 | todo |

## Phase 4: Notes, images and lookups

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 032 | [Lookup passes](032-lookup-passes.md) | 016, 017 | todo |
| 033 | [Document index](033-document-index.md) | 030, 032 | todo |
| 034 | [Obsidian vault mirror and access rules](034-obsidian-vault-mirror-and-access.md) | 010, 014 | todo |
| 035 | [Obsidian integration](035-obsidian-integration.md) | 018, 033, 034 | todo |
| 036 | [Web search integration](036-web-search-integration.md) | 032 | todo |
| 037 | [Vision input](037-vision-input.md) | 006, 016 | todo |
| 038 | [Scheduled captures](038-scheduled-captures.md) | 017, 018, 027 | todo |
| 039 | [Web follow-ups](039-web-follow-ups.md) | 009, 038 | todo |

## Integrations and email

Starts after the web client is complete, and before self-hosted inference and iOS.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 040 | [Integration authoring guide and scaffold](040-integration-authoring-guide.md) | 022, 035, 036 | todo |
| 041 | [Email forwarding intake](041-email-forwarding-intake.md) | 027, 040 | todo |
| 042 | [Gmail label intake](042-gmail-label-intake.md) | 021, 041 | todo |
| 043 | [Email sending and reply tracking](043-email-send-and-reply-tracking.md) | 038, 042 | todo |
| 044 | [OpenTelemetry tracing and MLflow](044-tracing-and-mlflow.md) | 022, 023 | todo |

## Self-hosted inference

Starts after the web client, the authoring guide and email are complete, and before any iOS ticket.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 045 | [Inference server deployment](045-inference-server-deployment.md) | 023, 026, 028, 031, 039, 043 | todo |

## iOS app

Starts only after the web client is complete, email is done, and 045 is `done`.

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 046 | [iOS project scaffold](046-ios-project-scaffold.md) | 045 | todo |
| 047 | [iOS sync engine](047-ios-sync-engine.md) | 005, 006, 046 | todo |
| 048 | [iOS text capture and inbox](048-ios-text-capture-and-inbox.md) | 047 | todo |
| 049 | [iOS voice capture and App Intent](049-ios-voice-capture-and-app-intent.md) | 048 | todo |
| 050 | [iOS photo capture and share extension](050-ios-photo-capture-and-share-extension.md) | 048 | todo |
| 051 | [iOS capture detail and approvals](051-ios-capture-detail-and-approvals.md) | 048, 018, 024 | todo |
| 052 | [iOS clarifications](052-ios-clarifications.md) | 051, 025, 026 | todo |
| 053 | [iOS action log, undo and approval settings](053-ios-action-log-and-approval-settings.md) | 051, 027, 028, 013 | todo |
| 054 | [iOS memory](054-ios-memory.md) | 048, 029, 031 | todo |
| 055 | [Badge pushes and widgets](055-badge-push-and-widgets.md) | 025, 027, 048 | todo |
| 056 | [iOS follow-ups](056-ios-follow-ups.md) | 048, 038, 039 | todo |

## Phase 6: Dashboard

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 057 | [E-ink dashboard](057-e-ink-dashboard.md) | 020, 021 | todo |

## Optional and stretch

| ID | Ticket | Depends on | Status |
| --- | --- | --- | --- |
| 058 | [Server-side transcription](058-server-side-transcription.md) | 006, 045 | todo |
| 059 | [Watch app](059-watch-app.md) | 049, 052 | todo |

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
