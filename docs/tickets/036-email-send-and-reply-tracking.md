# 036: Email sending and reply tracking

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 021, 033, 035
- **Spec:** §8.6 (blocking), §8.9, §13.2

## Goal

Donna can draft and send email replies (always blocking approval) and follow up on whether a thread got a reply. Agent tools go through a shipped email MCP server. Capture intake stays native (034, 035).

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- In-process email MCP server, registered through the adapter from 020. Impure tool `message.send` (`to`, `subject`, `body`, `thread_id?`, `in_reply_to?`), default `blocking`; display shows recipients and the full body for review; no undo after sending (mark undo unavailable; consider a short send delay with cancel if Gmail supports it, and record the decision).
- Decide with the user: send through Gmail API (needs send scope) or SMTP. Update the spec.
- Pure tool `email.thread` (`thread_id`) for reading a thread when planning, including whether it has a reply after a sent message, with sender and snippet.
- `Refresh` on `message.send` refs uses the same thread read.

## Out of scope

Other messaging services.

## Acceptance criteria

- [ ] A plan with `message.send` and other `auto` actions runs nothing until the send is approved (spec §8.6).
- [ ] Rejecting the send triggers re-triage with the reason.
- [ ] `docs/integrations.md` matches this integration, including any corrections found while building it.

## Notes
