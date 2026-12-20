# 042: Obsidian vault mirror and access rules

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 010, 018
- **Spec:** §8.5.3, §2.3 (`integrations.obsidian`), §3.1

## Goal

The vault mirrored to a directory on the VPS by the Self-hosted LiveSync CLI, and a safe Go layer for reading and writing it under configurable access rules.

## Scope

- Deploy: a `livesync-cli` service in `deploy/docker-compose.yml` running `daemon` against the user's existing CouchDB, mirroring into a volume shared with `donna`. Its own CouchDB user; E2EE passphrase from the environment if the vault uses it. Runbook in `deploy/README.md`, including the "many files missing" start-up safety stop and how to recover.
- `backend/integrations/obsidian/vault/`: access rules from config (ordered globs, `none`/`read`/`write`, optional trust, default), checked on every operation; path normalisation that rejects traversal and symlink escapes; read, list, create, append under a heading (creating it), replace a section, copy an attachment into `attachments_folder`; every write is atomic (temp file and rename) and returns the before and after SHA-256 for undo.
- Health: mirror directory present and recently synced (`/health` and `GET /integrations`).

## Out of scope

Lookups, actions, indexing (043).

## Acceptance criteria

- [ ] Access rule tests: first match wins, default applies, `none` paths cannot be read or listed, writes need `write`, `../` and symlinks escaping the vault are rejected.
- [ ] Section edit tests on tricky Markdown (nested headings, headings in code blocks, frontmatter, no trailing newline).
- [ ] The mirror runs against the user's CouchDB and a note written by the Go layer appears in Obsidian on another device (manual test, or pending with the user's steps listed).

## Notes

- Needs the user's CouchDB details; prepare everything and ask them for the manual steps.
