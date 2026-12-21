# 043: Email sending and reply tracking

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 038, 042
- **Spec:** §8.6 (blocking), §8.9, §13.2

## Goal

Donna can draft and send email replies (always blocking approval) and follow up on whether a thread got a reply.

## Scope

- Action `message.send` (`to`, `subject`, `body`, `thread_id?`, `in_reply_to?`), default `blocking`; `Display` shows recipients and the full body for review; no undo after sending (mark undo unavailable; consider a short send delay with cancel if Gmail supports it, and record the decision).
- Decide with the user: send through Gmail API (needs send scope) or SMTP. Update the spec.
- `Refresh` on `message.send` refs: whether the thread has a reply after the sent message, with sender and snippet.
- Lookup `email.thread` (`thread_id`) for reading a thread when planning.
- Eval cases: reply drafted and blocking; scheduled follow-up after two days with and without a reply (using 038).

## Out of scope

Other messaging services.

## Acceptance criteria

- [ ] A plan with `message.send` and other `auto` actions runs nothing until the send is approved (spec §8.6).
- [ ] Rejecting the send triggers re-triage with the reason.
- [ ] The follow-up eval cases pass with the configured model (or results recorded).

## Notes
