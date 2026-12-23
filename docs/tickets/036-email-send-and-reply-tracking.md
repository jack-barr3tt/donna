# 036: Email sending and reply tracking

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 023, 033, 035
- **Spec:** §13.2, §8.6, §8.9

## Goal

Donna can propose email replies and check later whether they were answered.

## Scope

- Check first whether an existing Gmail MCP server covers both tools; if it does, use it through config and update the spec.
- Otherwise `backend/servers/email/`: impure `message_send` (`to`, `subject`, `body`, `thread_id?`, `in_reply_to?`), default `manual`, and pure, untrusted `thread_read` (`thread_id`).
- Decide with the user: Gmail API or SMTP for sending. Update the spec.
- Approval cards show long arguments, such as an email body, in full with line breaks.
- Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

Other messaging services.

## Acceptance criteria

- [ ] `message_send` asks for approval by default and follows the user's rule when it is changed.
- [ ] A send whose outcome is unknown is not repeated without approval, and the agent checks the thread first.
- [ ] Rejecting a draft with a reason leads to a revised draft.
- [ ] A follow-up finds whether a thread has a reply (manual test or recorded as pending).
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes
