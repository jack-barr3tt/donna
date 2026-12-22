# 034: Email forwarding intake

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 021, 025
- **Spec:** §13.2, §11

## Goal

Mail forwarded to a dedicated address becomes an untrusted capture that can never auto-execute.

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- Ask the user which mail provider hosts the address and whether it offers an inbound webhook; otherwise use IMAP polling. Record the decision in the spec.
- `backend/integrations/email/` with a `CaptureSource` named `email`, trust `untrusted`: webhook route `POST /captures/email` (verified with the provider's signature scheme) or an IMAP poller job (IDLE or interval, processed mail moved to a folder).
- Parse MIME: prefer text/plain, else convert HTML to text; strip quoted replies and signatures where practical; headers (from, to, subject, date, message ID) into metadata; attachments ignored for now (note it as a later improvement).
- Prompt: email body in a clearly delimited untrusted block, as spec §11 describes.
- Allow-list of sender addresses in config; others are dropped and logged.

## Out of scope

Gmail labels (035), sending (036).

## Acceptance criteria

- [ ] Parser tests on real-world MIME fixtures (multipart, HTML-only, forwarded chains).
- [ ] Every action from an email capture is `manual` or `blocking` regardless of rules.
- [ ] A forwarded email produces an approvable plan end to end (manual test or recorded as pending).
- [ ] `docs/integrations.md` matches this integration, including any corrections found while building it.

## Notes
