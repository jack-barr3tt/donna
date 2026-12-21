# 032: Document index

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 029, 031
- **Spec:** §8.4.2, §5.1 (`documents`)

## Goal

A generic searchable index that any integration can feed, with a core cross-integration search lookup.

## Scope

- `documents` table per §5.1 with full-text and vector columns and indexes.
- `backend/index/`: `Writer` given to `Indexer` implementations (`Upsert(doc)`, `Delete(docID)`, `Sync(allIDs)` to drop vanished documents); chunking by Markdown heading, falling back to paragraphs, with a size cap; only chunks whose content hash changed are re-embedded; embedding via the job from 029.
- Search via the shared hybrid search (029), filtered by integration and excluding disabled integrations.
- Core lookup `documents.search` (`query`, `integration?`) and a helper for integrations to offer narrower lookups over their own documents.
- Optional `ContextProvider` helper: top N related chunks for a capture, for integrations that want automatic context.
- Results carry each document's trust level.

## Out of scope

Obsidian specifics (034).

## Acceptance criteria

- [ ] Tests with a toy indexer: insert, update (only changed chunks re-embedded), delete, `Sync` removing missing docs.
- [ ] Disabling an integration hides its documents from search.
- [ ] Heading-path `section` values are correct for nested headings.

## Notes
