# 041: iOS project scaffold

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 040
- **Spec:** §12.2

## Goal

An iOS project with all targets, a shared local database, a generated API client and a login screen, ready for the sync engine and capture features. Starts only after the web client is complete, evals and tracing are done, and the inference server is deployed.

## Scope

- `ios/project.yml` (XcodeGen): app target `Donna` (iOS 26), share extension, widget extension, shared Swift package or framework `DonnaKit` for code used by every target, App Group shared container, Keychain sharing group, Swift Testing test target.
- `DonnaKit`: GRDB database in the App Group container with a migrator; tables mirroring server records (`captures`, `attachments`; later tickets add more), `sync_state` (cursor), and `outbox` (op_id, type, payload JSON, created_at, attempts, last_error). Tool calls are stored and rendered generically, never per tool.
- API client generated with Swift OpenAPI Generator from `api/openapi.yaml` (symlink or copy step in `project.yml`; document which). Schemas are in `api/schemas.yaml`. OpenAPI paths are under `/api`.
- Login screen: server URL, account password. The phone cannot assume the page origin, so it asks for the server URL (the Donna origin; the client calls `{server URL}/api/...`). Refresh token in the shared Keychain; access JWT in memory. A "Test connection" button calling an authenticated route.
- App shell: tab or sidebar navigation with placeholder screens (Inbox, Approvals, Memory, Settings).

## Out of scope

Sync engine (042), capture UI (043 onwards).

## Acceptance criteria

- [ ] `xcodegen && xcodebuild build` succeeds for all targets; tests run on a simulator.
- [ ] Database tests: migrations apply on a fresh store; the database is readable from the share extension's container path.
- [ ] Login stores the refresh token in the Keychain and "Test connection" reports success against a local backend.

## Notes

- iOS tests run locally. There is no macOS Woodpecker agent. If one is added later, add a pipeline that runs `xcodegen` and `xcodebuild test` on iOS changes.
