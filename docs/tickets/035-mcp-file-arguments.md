# 035: MCP file arguments

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 006, 021, 027
- **Spec:** §8.4, §6.2, §8.8

## Goal

The agent can hand a capture attachment to a tool without putting the file bytes through the model.

## Scope

- Recognise MCP file arguments from the tool schema (`x-mcp-file` / `io.modelcontextprotocol/files`). The model sees a host-defined handle, such as an attachment ID from the capture thread.
- After the call is approved, Core replaces the handle with file metadata and sends the bytes the way that server's file extension specifies: inline for a small file, or an upload to a target the server returns. Upload targets and file bytes stay out of tool results the model reads.
- Reject a handle that is not an attachment of this capture, or whose bytes have been purged.
- Clients render the handle in the call arguments like any other argument. They contain no per-tool file UI.
- Tests use the catalogue test server with a file-marked argument.

## Out of scope

A notes MCP server. A web search MCP server. Service-specific attachment handling. Per-folder trust.

## Acceptance criteria

- [x] A planned call with a capture attachment handle executes and the test server receives the file; the model never sees the bytes or an upload URL.
- [x] A handle from another capture, or a purged attachment, fails the call with a result the agent can act on.
- [x] A tool without file-marked arguments is unchanged.
- [x] Approval cards show the handle, not the file contents.

## Notes

- The catalogue rewrites `x-mcp-file` arguments to a string handle before the agent sees the schema. Stored plan arguments keep that handle, so approval cards and capture detail show the attachment ID. After approval, or when a pure tool runs, the catalogue replaces the handle with MCP `FileInput` metadata and sends the bytes.
- A file at most the server's `maxInlineBytes` goes inline as base64 `data`. A larger file is sent out of band: the first `tools/call` omits `data`, the server returns an upload target, the catalogue uploads the bytes, then retries with `requestState`. Upload URLs, target headers and inline `data` are stripped from the result text.
- The thread lists this capture's attachment IDs. A handle from another capture, a missing upload, or a purged attachment fails the call with an error result the agent can read.
- The duck-pond test server adds impure `duck_photo` with an `x-mcp-file` argument. Tests live in `shared/tools/files_test.go` and `shared/plans/execute_test.go`.
- Downloads are not implemented. The gift-idea example in spec §8.8 still needs a notes MCP server that accepts a file argument.
- The eval runner is not in the repository yet, so evals were not run.
