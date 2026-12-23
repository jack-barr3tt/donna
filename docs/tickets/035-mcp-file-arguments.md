# 035: MCP file arguments

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** todo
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

- [ ] A planned call with a capture attachment handle executes and the test server receives the file; the model never sees the bytes or an upload URL.
- [ ] A handle from another capture, or a purged attachment, fails the call with a result the agent can act on.
- [ ] A tool without file-marked arguments is unchanged.
- [ ] Approval cards show the handle, not the file contents.

## Notes

- Core MCP has no standard file input today. Claude implements the experimental MCP files extension; ChatGPT uses `openai/fileParams` with a `file_id` and a short-lived `download_url`. Prefer the MCP files extension, and record in Notes if a server the user actually runs only accepts another shape.
- The gift-idea example in spec §8.8 depends on this ticket: the agent appends the note text and hands the photo through a file argument on the user's notes MCP server.
