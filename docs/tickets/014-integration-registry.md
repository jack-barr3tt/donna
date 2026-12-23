# 014: Integration registry and credentials

- **Phase:** 2, Triage v1
- **Status:** done
- **Depends on:** 002, 012
- **Spec:** §8.4, §8.4.1, §8.5.7, §5.1 (`integration_credentials`), §7 (`GET /integrations`)

## Goal

The integration interfaces and registry that the triage core uses for everything integration-specific, plus encrypted credential storage, proven with a test integration.

## Scope

- `backend/integrations/registry.go`: the interfaces in spec §8.4 (`Integration`, `CaptureSource`, `ContextProvider`, `LookupProvider`, `ActionProvider`, `ActionType`, `LookupType`, `Indexer`, `Fake`, `PanelProvider`) and shared types (`ContextBlock` with trust and token budget, `ExternalRef`, `Undo`, `Display`, `ApprovalMode`, `Trust`).
- Registration from `main.go` with each integration's config section (raw `map[string]any` decoded by the integration into its own struct); disabled integrations are skipped; startup fails on duplicate lookup or action names, naming the two integrations.
- Registry outputs: the list of enabled lookup and action types; a JSON Schema fragment per type (used by 016 to build the plan schema); prompt documentation per type (description and example); default approval per type; health of each integration.
- Core action and lookup types from §8.5.7 are registered by the core through the same interfaces (implementations land in their own tickets: `none` here, `capture.schedule` in 035, `documents.search` in 030). Memory is an always-on integration in 029.
- `integration_credentials` table, encrypted with AES-GCM using `ENCRYPTION_KEY` from the environment; a small API (`Get`, `Put`, `Delete` by integration and name) for integrations. Reuse `backend/crypto` (`ParseKey`, `Encrypt`, `Decrypt`) from ticket 013.
- `GET /integrations` (name, enabled, healthy, error).
- `backend/integrations/testint/` (build-tagged for tests only, or under `internal/`): a toy integration exercising every role, used by later core tests.

## Out of scope

MCP adapter and MCP servers (020 onwards). Plan schema assembly and validation (016).

## Acceptance criteria

- [x] Tests: registering the toy integration exposes its types, schemas, docs and defaults; disabling it removes them; a name clash fails startup with a clear message.
- [x] Credentials round-trip encrypted; the stored bytes are not the plaintext; a wrong key fails to decrypt with a clear error.
- [x] No package outside `integrations/` imports an integration package (add a test or lint rule, e.g. `depguard`, that enforces this).

## Notes

- This ticket records what was built at the time. The current design is in spec §3.2 and §8; ticket 018 replaces the registry with the tool catalogue and keeps the credential store. Ticket numbers above 017 mentioned here refer to an earlier plan.
- `config.Integrations` is `map[string]map[string]any`. Each integration decodes its section with `integrations.Decode`. `integrations.Enabled` treats a missing section or missing `enabled` as disabled. Core still sets defaults for the example sections in `config.example.yaml`; each later integration ticket validates its own keys at registration.
- `main.go` builds the registry, registers core types (`none` for now), and will register each real integration. Ticket 016 should take the registry from `main.go`. Later tickets that need tokens should keep the `integrations.Credentials` value created at startup (`Get`/`Put`/`Delete`).
- Core types are registered with `RegisterCore` and omitted from `GET /integrations`. Disabled integrations are recorded with `RegisterDisabled` so the endpoint can list them.
- Lookup and action `Params` are JSON Schema fragments (`json.RawMessage`). `index.Writer` is a stub for ticket 030.
- Ticket 019 replaces `LookupProvider` with pure actions on `ActionType`. Ticket 020 maps MCP tools onto those types and moves `none` onto the core MCP server. Ticket 055 adds `js.run` through that adapter.
- The toy integration lives in `backend/integrations/testint` with no build tag, so later core tests can import it. Production `main.go` does not. It pretends to manage a pond of rubber ducks (`ducks.search`, `duck.add`): concrete enough to picture, and not a real Donna integration. `depguard` allows `main.go`, the `integrations` tree, and `_test` packages to import integration packages.
- `GET /integrations` returns `{name, enabled, healthy, error?}`.
- `app_secrets` and `integration_credentials` stay separate. Both stores use `crypto.LoadKey` and `crypto.Key` for encrypt and decrypt.
