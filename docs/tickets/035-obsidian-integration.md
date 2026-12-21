# 035: Obsidian integration

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 018, 033, 034
- **Spec:** §8.5.3, §8.8 (example)

## Goal

Donna can find, read and write Obsidian notes as an integration: indexer, context, lookups and note actions with safe undo.

## Scope

- `Indexer`: fsnotify watcher on the vault plus a periodic rescan, feeding readable notes to the document index with path as `doc_id` and trust from access rules; dropping notes that become unreadable after a rules change.
- Context provider: top 5 related chunks for the capture.
- Lookups `notes.search` (`query`, `folder?`) and `notes.read` (`path`, `heading?`).
- Actions `note.create`, `note.append` (with `heading?` and `image_ids?`), `note.replace_section`, default `manual`; `Validate` checks write access and existence; undo checks the file hash and refuses with a message if the user edited the note since; `Display` with an `obsidian://` link.
- `Fake` from `fixtures.obsidian` (`notes` map of path to content, `access` rules).
- Eval cases: append to an existing list note under a heading, create a note when none exists, refuse to write to a read-only folder.

## Out of scope

Image identification (037, 036).

## Acceptance criteria

- [ ] Tests on a temp vault: each action's execute and undo, undo refused after an external edit, images copied and embedded.
- [ ] Editing a note on disk updates its index entry within the watcher interval.
- [ ] Eval cases pass with the configured model (or results recorded if the model is unavailable).

## Notes
