import type { useCreateThread } from "../api/generated";
import { requestError } from "../api/errors";
import { capturedTimeZone } from "./inbox";
import { createAttachments, uploadThreadImages } from "./images";
import type { PendingImage } from "./images";
import {
  getScratchpadSnapshot,
  markScratchpadFailed,
  markScratchpadSent,
  scratchpadHasContent,
  setScratchpadSending,
} from "./scratchpad";

type CreateThread = ReturnType<typeof useCreateThread>["mutateAsync"];

let createThread: CreateThread | null = null;
let sending = false;
let pendingUpload: { threadId: string; body: string; images: PendingImage[] } | null = null;

export function setScratchpadCreateThread(next: CreateThread | null): void {
  createThread = next;
}

export async function sendScratchpad(): Promise<void> {
  if (sending || !createThread) {
    return;
  }
  const snapshot = getScratchpadSnapshot();
  if (!scratchpadHasContent(snapshot)) {
    return;
  }
  const body = pendingUpload?.body ?? snapshot.text.trim();
  const images = pendingUpload?.images ?? snapshot.images;
  sending = true;
  setScratchpadSending(true);
  try {
    let threadId = pendingUpload?.threadId;
    if (!threadId) {
      threadId = crypto.randomUUID();
      await createThread({
        data: {
          id: threadId,
          source: images.length > 0 && !body ? "photo" : "text",
          body,
          captured_at: new Date().toISOString(),
          captured_tz: capturedTimeZone(),
          trust: "trusted",
          attachments: images.length > 0 ? createAttachments(images) : undefined,
        },
      });
      pendingUpload = { threadId, body, images };
    }
    if (images.length > 0) {
      await uploadThreadImages(threadId, images);
    }
    pendingUpload = null;
    markScratchpadSent(
      body,
      images.map((image) => image.id),
    );
  } catch (err) {
    markScratchpadFailed(requestError(err, "Could not send the scratchpad."));
  } finally {
    sending = false;
    if (getScratchpadSnapshot().sending) {
      setScratchpadSending(false);
    }
  }
}
