import { useEffect, useRef } from "react";
import { useCreateCapture } from "../api/generated";
import { requestError } from "../api/errors";
import { capturedTimeZone } from "../lib/inbox";
import {
  getScratchpadSnapshot,
  markScratchpadParagraphFailed,
  markScratchpadParagraphSent,
  scratchpadHeldIndexes,
  scratchpadIdleMs,
} from "../lib/scratchpad";

export function ScratchpadFlush() {
  const create = useCreateCapture();
  const createRef = useRef(create.mutateAsync);
  const submittingRef = useRef(new Set<string>());
  const flushingRef = useRef(false);

  useEffect(() => {
    createRef.current = create.mutateAsync;
  }, [create.mutateAsync]);

  useEffect(() => {
    async function flushIdle() {
      if (flushingRef.current) {
        return;
      }
      flushingRef.current = true;
      try {
        const now = Date.now();
        const held = scratchpadHeldIndexes();
        const due = getScratchpadSnapshot().paragraphs.filter(
          (paragraph, index) =>
            paragraph.text.trim() &&
            now - paragraph.editedAt >= scratchpadIdleMs &&
            !held.has(index) &&
            !submittingRef.current.has(paragraph.id),
        );

        for (const paragraph of due) {
          submittingRef.current.add(paragraph.id);
          const body = paragraph.text.trim();
          try {
            await createRef.current({
              data: {
                id: crypto.randomUUID(),
                source: "text",
                body,
                captured_at: new Date().toISOString(),
                captured_tz: capturedTimeZone(),
                trust: "trusted",
              },
            });
            markScratchpadParagraphSent(paragraph.id, body);
          } catch (err) {
            markScratchpadParagraphFailed(paragraph.id, requestError(err, "Could not send that paragraph."));
          } finally {
            submittingRef.current.delete(paragraph.id);
          }
        }
      } finally {
        flushingRef.current = false;
      }
    }

    const timer = window.setInterval(() => {
      void flushIdle();
    }, 250);
    return () => window.clearInterval(timer);
  }, []);

  return null;
}
