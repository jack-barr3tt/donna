# 030: Obsidian integration

- **Phase:** 4, Notes, images and search
- **Status:** todo
- **Depends on:** 018, 021, 028, 029
- **Spec:** §8.5.5, §8.8 (example)

## Goal

Donna can find, read and write Obsidian notes: a native indexer, and a notes MCP server for search, read and write with safe undo.

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- Native `Indexer`: fsnotify watcher on the vault plus a periodic rescan, feeding readable notes to the document index with path as `doc_id` and trust from access rules; dropping notes that become unreadable after a rules change.
- In-process notes MCP server, registered through the adapter from 020. Pure tools `notes.search` (`query`, `folder?`) and `notes.read` (`path`, `heading?`).
- Impure tools `note.create`, `note.append` (with `heading?` and `image_ids?`), `note.replace_section`, default `manual`; validation checks write access and existence; undo checks the file hash and refuses with a message if the user edited the note since; display includes an `obsidian://` link.
- `Fake` from `fixtures.obsidian` (`notes` map of path to content, `access` rules).

## Out of scope

Image identification (032, 031).

## Acceptance criteria

- [ ] Tests on a temp vault: each action's execute and undo, undo refused after an external edit, images copied and embedded.
- [ ] Editing a note on disk updates its index entry within the watcher interval.
- [ ] `docs/integrations.md` matches this integration, including any corrections found while building it.

## Notes
