# 028: Document index

- **Phase:** 4, Notes, images and search
- **Status:** todo
- **Depends on:** 019, 020, 027
- **Spec:** §8.4.2, §5.1 (`documents`)

## Goal

A generic searchable index that any integration can feed, with a core cross-integration search pure action.

## Scope

- `documents` table per §5.1 with full-text and vector columns and indexes.
- `backend/index/`: `Writer` given to `Indexer` implementations (`Upsert(doc)`, `Delete(docID)`, `Sync(allIDs)` to drop vanished documents); chunking by Markdown heading, falling back to paragraphs, with a size cap; only chunks whose content hash changed are re-embedded; embedding via the job from 027.
- Search via the shared hybrid search (027), filtered by integration and excluding disabled integrations.
- Add pure tool `documents.search` (`query`, `integration?`) to the core MCP server from 020, and a helper for integrations to offer narrower MCP search tools over their own documents.
- Results carry each document's trust level.

## Out of scope

Obsidian specifics (030).

## Acceptance criteria

- [ ] Tests with a toy indexer: insert, update (only changed chunks re-embedded), delete, `Sync` removing missing docs.
- [ ] Disabling an integration hides its documents from search.
- [ ] Heading-path `section` values are correct for nested headings.

## Notes
