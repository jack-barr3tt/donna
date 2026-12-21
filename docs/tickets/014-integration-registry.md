# 014: Integration registry and credentials

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 002, 012
- **Spec:** §8.4, §8.4.1, §8.5.5, §5.1 (`integration_credentials`), §7 (`GET /integrations`)

## Goal

The integration interfaces and registry that the triage core uses for everything integration-specific, plus encrypted credential storage, proven with a test integration.

## Scope

- `backend/integrations/registry.go`: the interfaces in spec §8.4 (`Integration`, `CaptureSource`, `ContextProvider`, `LookupProvider`, `ActionProvider`, `ActionType`, `LookupType`, `Indexer`, `Fake`, `PanelProvider`) and shared types (`ContextBlock` with trust and token budget, `ExternalRef`, `Undo`, `Display`, `ApprovalMode`, `Trust`).
- Registration from `main.go` with each integration's config section (raw `map[string]any` decoded by the integration into its own struct); disabled integrations are skipped; startup fails on duplicate lookup or action names, naming the two integrations.
- Registry outputs: the list of enabled lookup and action types; a JSON Schema fragment per type (used by 016 to build the plan schema); prompt documentation per type (description and example); default approval per type; health of each integration.
- Core action and lookup types from §8.5.5 are registered by the core through the same interfaces (implementations land in their own tickets: `none` here, memory in 028, `capture.schedule` in 037, `documents.search` in 032).
- `integration_credentials` table, encrypted with AES-GCM using `ENCRYPTION_KEY` from the environment; a small API (`Get`, `Put`, `Delete` by integration and name) for integrations. Reuse `backend/crypto` (`ParseKey`, `Encrypt`, `Decrypt`) from ticket 013.
- `GET /integrations` (name, enabled, healthy, error).
- `backend/integrations/testint/` (build-tagged for tests only, or under `internal/`): a toy integration exercising every role, used by later core tests.

## Out of scope

MCP adapter and MCP-backed integrations (018 onwards). Native integrations for services MCP cannot cover. Plan schema assembly and validation (016).

## Acceptance criteria

- [ ] Tests: registering the toy integration exposes its types, schemas, docs and defaults; disabling it removes them; a name clash fails startup with a clear message.
- [ ] Credentials round-trip encrypted; the stored bytes are not the plaintext; a wrong key fails to decrypt with a clear error.
- [ ] No package outside `integrations/` imports an integration package (add a test or lint rule, e.g. `depguard`, that enforces this).

## Notes
