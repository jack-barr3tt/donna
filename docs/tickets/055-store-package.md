# 055: Store package

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 032
- **Spec:** §2, §3.2, §4

## Goal

Every SQL operation against Donna tables lives in one `store` package, and rows that match an HTTP schema use the OpenAPI models.

## Scope

- Generate OpenAPI models from the app spec into `shared/apitypes`. The Fiber server stays in the API package.
- Create `shared/store` with methods such as `ListCaptures()`, `GetCapture()` and `CreateCapture()`. One `Store` holds the pool. Transactions use `store.WithTx`.
- Move SQL out of captures, attachments, plans, clarifications, memories, tools, auth, secrets, inference settings, sync and search.
- Domain packages keep business rules and call `store`.
- Use generated types where the row matches the API shape. Keep store-only structs for secrets, embeddings, computed API fields and internal job or thread data.
- Keep one working binary until 056.

## Out of scope

Process split (056), memory HTTP (057), deploy and CI (058).

## Acceptance criteria

- [x] No package other than `store` runs SQL against Donna tables.
- [x] Handlers return generated models with little or no mapping where the store row is already the API shape.
- [x] Existing tests pass.

## Notes

Production SQL against Donna tables is in `shared/store`. River's schema stays in `shared/jobs`. Tests still query the pool for setup and assertions.

Capture rows in `store` use `apitypes.Capture`. Domain packages still convert those rows to their own structs, and handlers still map those structs onto the Fiber models in `api/server`. The OpenAPI models live in `shared/apitypes` so later work can drop that mapping without making `store` import the Fiber package.
