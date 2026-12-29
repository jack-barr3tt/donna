import type { useCreateThread } from "../api/generated";
import { requestError } from "../api/errors";
import { capturedTimeZone } from "./inbox";
import {
  getScratchpadSnapshot,
  markScratchpadFailed,
  markScratchpadSent,
  setScratchpadSending,
} from "./scratchpad";

type CreateThread = ReturnType<typeof useCreateThread>["mutateAsync"];

let createThread: CreateThread | null = null;
let sending = false;

export function setScratchpadCreateThread(next: CreateThread | null): void {
  createThread = next;
}

export async function sendScratchpad(): Promise<void> {
  if (sending || !createThread) {
    return;
  }
  const body = getScratchpadSnapshot().text.trim();
  if (!body) {
    return;
  }
  sending = true;
  setScratchpadSending(true);
  try {
    await createThread({
      data: {
        id: crypto.randomUUID(),
        source: "text",
        body,
        captured_at: new Date().toISOString(),
        captured_tz: capturedTimeZone(),
        trust: "trusted",
      },
    });
    markScratchpadSent(body);
  } catch (err) {
    markScratchpadFailed(requestError(err, "Could not send the scratchpad."));
  } finally {
    sending = false;
    if (getScratchpadSnapshot().sending) {
      setScratchpadSending(false);
    }
  }
}
