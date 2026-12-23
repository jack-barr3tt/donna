# 030: Notes server

- **Phase:** 4, Notes, web, images and follow-ups
- **Status:** todo
- **Depends on:** 023, 028
- **Spec:** §8.5.5, §2.3 (`tools.notes`)

## Goal

Donna can find, read and write Obsidian notes through a self-contained MCP server with its own index.

## Scope

Split this ticket at the numbered steps if it is too large for one session.

1. **Vault layer** in `backend/servers/notes/`: access rules checked on every operation; path normalisation that rejects traversal and symlink escapes; read, list, create, append under a heading, replace a section, trash, copy an attachment; atomic writes; content hashes.
2. **Index** in the `notes` schema: fsnotify watcher plus periodic rescan, chunking by heading, embedding only changed chunks, dropping notes that vanish or become unreadable. Search through `backend/search/`.
3. **MCP server**: the tools in §8.5.5. Results carry the trust of their path. Writes refuse when the note's hash has changed.

Also: vault health in `GET /tools`, and a commented vault mount in the production Compose file. Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

Deploying a vault mirror.

## Acceptance criteria

- [ ] Access tests: first match wins, defaults apply, `none` paths cannot be read, listed or searched, `../` and symlink escapes are rejected.
- [ ] Section edits are correct with nested headings, headings in code blocks, frontmatter and no trailing newline.
- [ ] Editing a note on disk updates search, re-embedding only changed chunks.
- [ ] A write based on an outdated hash is refused.
- [ ] A note in an untrusted folder taints the capture that reads it.
- [ ] No other package imports the notes server except where servers are wired.
- [ ] A note Donna writes appears in Obsidian on another device (manual, or pending with the user's steps).
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes
