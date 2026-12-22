# 029: Obsidian vault mirror and access rules

- **Phase:** 4, Notes, images and search
- **Status:** todo
- **Depends on:** 010, 014
- **Spec:** §8.5.5, §2.3 (`integrations.obsidian`), §3.1

## Goal

A safe Go layer for reading and writing a vault directory the user already mirrors onto the VPS, under configurable access rules.

## Scope

- `backend/integrations/obsidian/vault/`: access rules from config (ordered globs, `none`/`read`/`write`, optional trust, default), checked on every operation; path normalisation that rejects traversal and symlink escapes; read, list, create, append under a heading (creating it), replace a section, copy an attachment into `attachments_folder`; every write is atomic (temp file and rename) and returns the before and after SHA-256 for undo.
- Health: vault directory present and readable (`/health` and `GET /integrations`).
- Production Compose mounts `integrations.obsidian.vault_path` into `donna` when that integration is enabled. Do not add a LiveSync or other mirror service to Donna's deploy stack.

## Out of scope

Pure actions, impure actions, indexing (030).

## Acceptance criteria

- [ ] Access rule tests: first match wins, default applies, `none` paths cannot be read or listed, writes need `write`, `../` and symlinks escaping the vault are rejected.
- [ ] Section edit tests on tricky Markdown (nested headings, headings in code blocks, frontmatter, no trailing newline).
- [ ] A note written by the Go layer appears in Obsidian on another device (manual test, or pending with the user's steps listed). The user runs the mirror.

## Notes

- Donna does not deploy LiveSync. The user mirrors the vault to `integrations.obsidian.vault_path`.
